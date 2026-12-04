package ledger

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type LateBillRequest struct {
	ID             string     `json:"id,omitempty"`
	IdempotencyKey string     `json:"idempotency_key"`
	AccountID      string     `json:"account_id"`
	ReservationID  string     `json:"reservation_id,omitempty"`
	Amount         int64      `json:"amount"`
	Currency       Currency   `json:"currency,omitempty"`
	Reason         string     `json:"reason,omitempty"`
	Source         Source     `json:"source"`
	OccurredAt     *time.Time `json:"occurred_at,omitempty"`
}

type LateBillResult struct {
	Bill      LateBill `json:"bill"`
	Duplicate bool     `json:"duplicate"`
}

func (l *Ledger) AppendLateBill(request LateBillRequest) (LateBillResult, error) {
	if request.Amount <= 0 {
		return LateBillResult{}, ErrInvalidAmount
	}
	accountID := strings.TrimSpace(request.AccountID)
	if accountID == "" {
		return LateBillResult{}, ErrAccountNotFound
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if request.IdempotencyKey != "" {
		if billID, exists := l.billKeys[request.IdempotencyKey]; exists {
			bill := l.bills[billID]
			bill.Duplicate = true
			l.bills[billID] = bill
			l.auditEvent(AuditEvent{
				Type:      "late_bill.duplicate_ignored",
				AccountID: accountID,
				BillID:    billID,
				Source:    request.Source,
				Amount:    request.Amount,
				Details:   map[string]any{"idempotency_key": request.IdempotencyKey},
			})
			return LateBillResult{Bill: bill, Duplicate: true}, nil
		}
	}
	if request.ID != "" {
		if bill, exists := l.bills[request.ID]; exists {
			bill.Duplicate = true
			l.bills[request.ID] = bill
			return LateBillResult{Bill: bill, Duplicate: true}, nil
		}
	}

	account, exists := l.accounts[accountID]
	if !exists {
		return LateBillResult{}, ErrAccountNotFound
	}
	if request.ReservationID != "" {
		reservation, exists := l.reservations[request.ReservationID]
		if !exists {
			return LateBillResult{}, ErrReservationNotFound
		}
		if reservation.AccountID != accountID {
			return LateBillResult{}, fmt.Errorf("ledger: late bill reservation belongs to another account")
		}
	}

	now := l.now()
	occurredAt := now
	if request.OccurredAt != nil {
		occurredAt = *request.OccurredAt
	}
	billID := strings.TrimSpace(request.ID)
	if billID == "" {
		billID = l.newID("bill")
	}
	source := request.Source
	if strings.TrimSpace(source.Type) == "" {
		source.Type = "late_bill"
	}
	if strings.TrimSpace(source.ID) == "" {
		source.ID = request.IdempotencyKey
	}

	bill := LateBill{
		ID:             billID,
		IdempotencyKey: request.IdempotencyKey,
		AccountID:      accountID,
		ReservationID:  request.ReservationID,
		Amount:         request.Amount,
		Currency:       account.Currency,
		Reason:         request.Reason,
		Source:         source,
		Status:         BillAppended,
		OccurredAt:     occurredAt,
		AppendedAt:     now,
	}
	if request.Currency != "" && request.Currency != account.Currency {
		return LateBillResult{}, fmt.Errorf("ledger: currency mismatch: request %q account %q", request.Currency, account.Currency)
	}

	if account.Available() >= request.Amount {
		chargedAt := now
		bill.Status = BillCharged
		bill.ChargedAt = &chargedAt
		account.Charged += request.Amount
		account.UpdatedAt = now
		l.accounts[accountID] = account
		l.auditEvent(AuditEvent{
			Type:      "late_bill.charged",
			AccountID: accountID,
			BillID:    billID,
			Source:    source,
			Amount:    request.Amount,
			Details: map[string]any{
				"reservation_id":  request.ReservationID,
				"idempotency_key": request.IdempotencyKey,
				"available_after": account.Available(),
			},
		})
	} else {
		bill.Status = BillPending
		l.auditEvent(AuditEvent{
			Type:      "late_bill.appended_pending",
			AccountID: accountID,
			BillID:    billID,
			Source:    source,
			Amount:    request.Amount,
			Details: map[string]any{
				"available": account.Available(),
				"reason":    "credit_quota_exceeded",
			},
		})
	}

	l.bills[billID] = bill
	if request.IdempotencyKey != "" {
		l.billKeys[request.IdempotencyKey] = billID
	}
	l.auditEvent(AuditEvent{
		Type:      "late_bill.appended",
		AccountID: accountID,
		BillID:    billID,
		Source:    source,
		Amount:    request.Amount,
		Details:   map[string]any{"status": string(bill.Status)},
	})
	return LateBillResult{Bill: bill, Duplicate: false}, nil
}

func (l *Ledger) ListLateBills(accountID string) []LateBill {
	l.mu.RLock()
	defer l.mu.RUnlock()
	bills := make([]LateBill, 0, len(l.bills))
	for _, bill := range l.bills {
		if accountID == "" || bill.AccountID == accountID {
			bills = append(bills, bill)
		}
	}
	sort.Slice(bills, func(i, j int) bool { return bills[i].AppendedAt.Before(bills[j].AppendedAt) })
	return bills
}

func (l *Ledger) ListAudit() []AuditEvent {
	return l.audit.List()
}
