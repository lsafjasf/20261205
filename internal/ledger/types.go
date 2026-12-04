package ledger

import (
	"errors"
	"time"
)

type Currency string

const CurrencyCNY Currency = "CNY"

type ReservationStatus string

const (
	StatusReserved        ReservationStatus = "reserved"
	StatusSettledSuccess  ReservationStatus = "settled_success"
	StatusSettledFailed   ReservationStatus = "settled_failed"
	StatusSettledCanceled ReservationStatus = "settled_canceled"
	StatusSettledDegraded ReservationStatus = "settled_degraded"
	StatusTimeoutReleased ReservationStatus = "timeout_released"
)

type Outcome string

const (
	OutcomeSuccess  Outcome = "success"
	OutcomeFailed   Outcome = "failed"
	OutcomeCanceled Outcome = "canceled"
	OutcomeDegraded Outcome = "degraded"
)

type BillStatus string

const (
	BillAppended BillStatus = "appended"
	BillCharged  BillStatus = "charged"
	BillPending  BillStatus = "pending"
)

type Permission string

const (
	PermissionOccupancyRead      Permission = "occupancy:read"
	PermissionAuditRead          Permission = "audit:read"
	PermissionAccountWrite       Permission = "account:write"
	PermissionReservationCreate  Permission = "reservation:create"
	PermissionSettlementWrite    Permission = "settlement:write"
	PermissionLateBillAppend     Permission = "late-bill:append"
	PermissionSettlementSuccess  Permission = "settlement:success:write"
	PermissionSettlementFailed   Permission = "settlement:failed:write"
	PermissionSettlementCanceled Permission = "settlement:canceled:write"
	PermissionSettlementDegraded Permission = "settlement:degraded:write"
)

var (
	ErrAccountNotFound     = errors.New("ledger: account not found")
	ErrReservationNotFound = errors.New("ledger: reservation not found")
	ErrBillNotFound        = errors.New("ledger: late bill not found")
	ErrCreditExhausted     = errors.New("ledger: credit quota exceeded")
	ErrReservationNotOpen  = errors.New("ledger: reservation is not in reserved state")
	ErrInvalidAmount       = errors.New("ledger: amount must be positive")
	ErrInvalidOutcome      = errors.New("ledger: unsupported settlement outcome")
	ErrInvalidCharge       = errors.New("ledger: charge amount exceeds reserved amount")
	ErrPermissionDenied    = errors.New("ledger: permission denied")
	ErrIdempotencyConflict = errors.New("ledger: idempotency key conflicts with another request")
)

type Source struct {
	Type        string         `json:"type"`
	ID          string         `json:"id"`
	Description string         `json:"description,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

type Account struct {
	ID          string    `json:"id"`
	Currency    Currency  `json:"currency"`
	CreditLimit int64     `json:"credit_limit"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	Reserved int64 `json:"reserved"`
	Charged  int64 `json:"charged"`
}

func (a *Account) Available() int64 {
	return a.CreditLimit - a.Reserved - a.Charged
}

type Reservation struct {
	ID             string            `json:"id"`
	AccountID      string            `json:"account_id"`
	Amount         int64             `json:"amount"`
	Currency       Currency          `json:"currency"`
	Status         ReservationStatus `json:"status"`
	Source         Source            `json:"source"`
	RequestID      string            `json:"request_id,omitempty"`
	TaskID         string            `json:"task_id,omitempty"`
	IdempotencyKey string            `json:"idempotency_key,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	ReservedAt     time.Time         `json:"reserved_at"`
	ExpiresAt      time.Time         `json:"expires_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
	SettlementID   string            `json:"settlement_id,omitempty"`
	ChargedAmount  int64             `json:"charged_amount"`
	ReleasedAmount int64             `json:"released_amount"`
}

type Settlement struct {
	ID             string    `json:"id"`
	ReservationID  string    `json:"reservation_id"`
	AccountID      string    `json:"account_id"`
	RequestID      string    `json:"request_id,omitempty"`
	Source         Source    `json:"source"`
	Outcome        Outcome   `json:"outcome"`
	Status         string    `json:"status"`
	ReservedAmount int64     `json:"reserved_amount"`
	ChargedAmount  int64     `json:"charged_amount"`
	ReleasedAmount int64     `json:"released_amount"`
	DiscountAmount int64     `json:"discount_amount,omitempty"`
	Currency       Currency  `json:"currency"`
	Reason         string    `json:"reason,omitempty"`
	IdempotencyKey string    `json:"idempotency_key,omitempty"`
	ActorID        string    `json:"actor_id"`
	SettledAt      time.Time `json:"settled_at"`
}

type LateBill struct {
	ID             string     `json:"id"`
	IdempotencyKey string     `json:"idempotency_key"`
	AccountID      string     `json:"account_id"`
	ReservationID  string     `json:"reservation_id,omitempty"`
	Amount         int64      `json:"amount"`
	Currency       Currency   `json:"currency"`
	Reason         string     `json:"reason,omitempty"`
	Source         Source     `json:"source"`
	Status         BillStatus `json:"status"`
	OccurredAt     time.Time  `json:"occurred_at"`
	AppendedAt     time.Time  `json:"appended_at"`
	ChargedAt      *time.Time `json:"charged_at,omitempty"`
	Duplicate      bool       `json:"duplicate,omitempty"`
}

type AuditEvent struct {
	ID            string         `json:"id"`
	At            time.Time      `json:"at"`
	Type          string         `json:"type"`
	AccountID     string         `json:"account_id,omitempty"`
	ReservationID string         `json:"reservation_id,omitempty"`
	SettlementID  string         `json:"settlement_id,omitempty"`
	BillID        string         `json:"bill_id,omitempty"`
	ActorID       string         `json:"actor_id,omitempty"`
	Source        Source         `json:"source,omitempty"`
	Amount        int64          `json:"amount,omitempty"`
	Details       map[string]any `json:"details,omitempty"`
}

type Principal struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Roles       []string            `json:"roles"`
	Permissions map[Permission]bool `json:"permissions"`
}

func (p Principal) Can(permission Permission) bool {
	return p.Permissions != nil && p.Permissions[permission]
}

func SettlementPermission(outcome Outcome) Permission {
	switch outcome {
	case OutcomeSuccess:
		return PermissionSettlementSuccess
	case OutcomeFailed:
		return PermissionSettlementFailed
	case OutcomeCanceled:
		return PermissionSettlementCanceled
	case OutcomeDegraded:
		return PermissionSettlementDegraded
	default:
		return PermissionSettlementWrite
	}
}
