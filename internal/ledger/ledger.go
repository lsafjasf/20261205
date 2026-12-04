package ledger

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type Ledger struct {
	mu              sync.RWMutex
	accounts        map[string]Account
	reservations    map[string]Reservation
	reservationKeys map[string]string
	settlements     map[string]Settlement
	settlementKeys  map[string]string
	bills           map[string]LateBill
	billKeys        map[string]string
	audit           *AuditLog
	now             func() time.Time
	newID           func(string) string
}

type Option func(*Ledger)

func WithClock(now func() time.Time) Option {
	return func(l *Ledger) {
		if now != nil {
			l.now = now
		}
	}
}

func WithIDGenerator(generator func(string) string) Option {
	return func(l *Ledger) {
		if generator != nil {
			l.newID = generator
		}
	}
}

func WithAuditLog(audit *AuditLog) Option {
	return func(l *Ledger) {
		if audit != nil {
			l.audit = audit
		}
	}
}

func New(options ...Option) (*Ledger, error) {
	audit, err := NewAuditLog("")
	if err != nil {
		return nil, err
	}
	l := &Ledger{
		accounts:        make(map[string]Account),
		reservations:    make(map[string]Reservation),
		reservationKeys: make(map[string]string),
		settlements:     make(map[string]Settlement),
		settlementKeys:  make(map[string]string),
		bills:           make(map[string]LateBill),
		billKeys:        make(map[string]string),
		audit:           audit,
		now:             func() time.Time { return time.Now().UTC() },
		newID:           defaultID,
	}
	for _, option := range options {
		option(l)
	}
	return l, nil
}

func (l *Ledger) Close() error {
	return l.audit.Close()
}

func (l *Ledger) auditEvent(event AuditEvent) {
	if event.ID == "" {
		event.ID = l.newID("audit")
	}
	if event.At.IsZero() {
		event.At = l.now()
	}
	_ = l.audit.Append(event)
}

func (l *Ledger) CreateAccount(id string, creditLimit int64, currency Currency) (Account, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Account{}, errors.New("ledger: account id is required")
	}
	if creditLimit <= 0 {
		return Account{}, fmt.Errorf("%w: credit limit must be positive", ErrInvalidAmount)
	}
	if currency == "" {
		currency = CurrencyCNY
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if _, exists := l.accounts[id]; exists {
		return Account{}, fmt.Errorf("ledger: account %q already exists", id)
	}
	now := l.now()
	account := Account{
		ID:          id,
		Currency:    currency,
		CreditLimit: creditLimit,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	l.accounts[id] = account
	l.auditEvent(AuditEvent{Type: "account.created", AccountID: id, Amount: creditLimit, Details: map[string]any{"credit_limit": creditLimit}})
	return account, nil
}

func (l *Ledger) EnsureAccount(id string, creditLimit int64, currency Currency) Account {
	l.mu.Lock()
	defer l.mu.Unlock()
	if account, exists := l.accounts[id]; exists {
		return account
	}
	if creditLimit <= 0 {
		creditLimit = 1_000_000
	}
	if currency == "" {
		currency = CurrencyCNY
	}
	now := l.now()
	account := Account{ID: id, Currency: currency, CreditLimit: creditLimit, CreatedAt: now, UpdatedAt: now}
	l.accounts[id] = account
	l.auditEvent(AuditEvent{Type: "account.created", AccountID: id, Amount: creditLimit})
	return account
}

func (l *Ledger) GetAccount(id string) (Account, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	account, exists := l.accounts[id]
	if !exists {
		return Account{}, ErrAccountNotFound
	}
	return account, nil
}

type ReserveRequest struct {
	AccountID      string        `json:"account_id"`
	Amount         int64         `json:"amount"`
	Currency       Currency      `json:"currency"`
	Source         Source        `json:"source"`
	RequestID      string        `json:"request_id"`
	TaskID         string        `json:"task_id"`
	IdempotencyKey string        `json:"idempotency_key"`
	TTL            time.Duration `json:"-"`
	TTLSeconds     int64         `json:"ttl_seconds,omitempty"`
	ExpiresAt      *time.Time    `json:"expires_at,omitempty"`
}

func (l *Ledger) Reserve(request ReserveRequest) (Reservation, error) {
	if request.Amount <= 0 {
		return Reservation{}, ErrInvalidAmount
	}
	accountID := strings.TrimSpace(request.AccountID)
	if accountID == "" {
		return Reservation{}, ErrAccountNotFound
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if request.IdempotencyKey != "" {
		if reservationID, exists := l.reservationKeys[request.IdempotencyKey]; exists {
			return l.reservations[reservationID], nil
		}
	}

	account, exists := l.accounts[accountID]
	if !exists {
		return Reservation{}, ErrAccountNotFound
	}
	if request.Currency != "" && request.Currency != account.Currency {
		return Reservation{}, fmt.Errorf("ledger: currency mismatch: request %q account %q", request.Currency, account.Currency)
	}
	if account.Available() < request.Amount {
		l.auditEvent(AuditEvent{
			Type:      "reservation.rejected",
			AccountID: accountID,
			Amount:    request.Amount,
			Source:    request.Source,
			Details: map[string]any{
				"available": account.Available(),
				"required":  request.Amount,
				"reason":    "credit_quota_exceeded",
			},
		})
		return Reservation{}, fmt.Errorf("%w: account=%s available=%d requested=%d", ErrCreditExhausted, accountID, account.Available(), request.Amount)
	}

	now := l.now()
	expiresAt := now.Add(5 * time.Minute)
	if request.TTL > 0 {
		expiresAt = now.Add(request.TTL)
	} else if request.TTLSeconds > 0 {
		expiresAt = now.Add(time.Duration(request.TTLSeconds) * time.Second)
	}
	if request.ExpiresAt != nil {
		expiresAt = *request.ExpiresAt
	}

	source := request.Source
	if strings.TrimSpace(source.Type) == "" {
		source.Type = "http_request"
	}
	if strings.TrimSpace(source.ID) == "" {
		source.ID = request.RequestID
	}

	reservationID := l.newID("res")
	reservation := Reservation{
		ID:             reservationID,
		AccountID:      accountID,
		Amount:         request.Amount,
		Currency:       account.Currency,
		Status:         StatusReserved,
		Source:         source,
		RequestID:      request.RequestID,
		TaskID:         request.TaskID,
		IdempotencyKey: request.IdempotencyKey,
		CreatedAt:      now,
		ReservedAt:     now,
		ExpiresAt:      expiresAt,
		UpdatedAt:      now,
	}

	account.Reserved += request.Amount
	account.UpdatedAt = now
	l.accounts[accountID] = account
	l.reservations[reservationID] = reservation
	if request.IdempotencyKey != "" {
		l.reservationKeys[request.IdempotencyKey] = reservationID
	}

	l.auditEvent(AuditEvent{
		Type:          "reservation.reserved",
		AccountID:     accountID,
		ReservationID: reservationID,
		Source:        source,
		Amount:        request.Amount,
		Details: map[string]any{
			"request_id":      request.RequestID,
			"task_id":         request.TaskID,
			"expires_at":      expiresAt,
			"available_after": account.Available(),
		},
	})
	return reservation, nil
}

func (l *Ledger) GetReservation(id string) (Reservation, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	reservation, exists := l.reservations[id]
	if !exists {
		return Reservation{}, ErrReservationNotFound
	}
	return reservation, nil
}

func (l *Ledger) ListReservations(accountID string) []Reservation {
	l.mu.RLock()
	defer l.mu.RUnlock()
	reservations := make([]Reservation, 0, len(l.reservations))
	for _, reservation := range l.reservations {
		if accountID == "" || reservation.AccountID == accountID {
			reservations = append(reservations, reservation)
		}
	}
	sort.Slice(reservations, func(i, j int) bool {
		return reservations[i].CreatedAt.Before(reservations[j].CreatedAt)
	})
	return reservations
}
