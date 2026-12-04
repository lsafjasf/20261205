package ledger

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

type SettleRequest struct {
	ReservationID  string  `json:"reservation_id"`
	Outcome        Outcome `json:"outcome"`
	ChargeAmount   *int64  `json:"charge_amount,omitempty"`
	Reason         string  `json:"reason,omitempty"`
	IdempotencyKey string  `json:"idempotency_key,omitempty"`
	ActorID        string  `json:"actor_id,omitempty"`
}

func reservationStatusForOutcome(outcome Outcome) (ReservationStatus, error) {
	switch outcome {
	case OutcomeSuccess:
		return StatusSettledSuccess, nil
	case OutcomeFailed:
		return StatusSettledFailed, nil
	case OutcomeCanceled:
		return StatusSettledCanceled, nil
	case OutcomeDegraded:
		return StatusSettledDegraded, nil
	default:
		return "", ErrInvalidOutcome
	}
}

func defaultChargeAmount(outcome Outcome, reserved int64) int64 {
	switch outcome {
	case OutcomeSuccess:
		return reserved
	case OutcomeDegraded:
		return reserved / 2
	default:
		return 0
	}
}

func (l *Ledger) Settle(request SettleRequest) (Settlement, error) {
	reservationID := strings.TrimSpace(request.ReservationID)
	if reservationID == "" {
		return Settlement{}, ErrReservationNotFound
	}
	status, err := reservationStatusForOutcome(request.Outcome)
	if err != nil {
		return Settlement{}, err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if request.IdempotencyKey != "" {
		if settlementID, exists := l.settlementKeys[request.IdempotencyKey]; exists {
			return l.settlements[settlementID], nil
		}
	}

	reservation, exists := l.reservations[reservationID]
	if !exists {
		return Settlement{}, ErrReservationNotFound
	}
	if reservation.Status != StatusReserved {
		if reservation.SettlementID != "" {
			if settlement, ok := l.settlements[reservation.SettlementID]; ok {
				return Settlement{}, fmt.Errorf("%w: reservation=%s settled as %s", ErrReservationNotOpen, reservationID, settlement.Outcome)
			}
		}
		return Settlement{}, fmt.Errorf("%w: reservation=%s status=%s", ErrReservationNotOpen, reservationID, reservation.Status)
	}

	charge := defaultChargeAmount(request.Outcome, reservation.Amount)
	if request.ChargeAmount != nil {
		charge = *request.ChargeAmount
	}
	if charge < 0 || charge > reservation.Amount {
		return Settlement{}, fmt.Errorf("%w: reserved=%d charge=%d", ErrInvalidCharge, reservation.Amount, charge)
	}
	released := reservation.Amount - charge
	now := l.now()
	settlementID := l.newID("stl")
	actorID := strings.TrimSpace(request.ActorID)
	if actorID == "" {
		actorID = "system"
	}

	account := l.accounts[reservation.AccountID]
	account.Reserved -= reservation.Amount
	account.Charged += charge
	account.UpdatedAt = now
	l.accounts[reservation.AccountID] = account

	reservation.Status = status
	reservation.ChargedAmount = charge
	reservation.ReleasedAmount = released
	reservation.SettlementID = settlementID
	reservation.UpdatedAt = now
	l.reservations[reservationID] = reservation

	settlement := Settlement{
		ID:             settlementID,
		ReservationID:  reservationID,
		AccountID:      reservation.AccountID,
		RequestID:      reservation.RequestID,
		Source:         reservation.Source,
		Outcome:        request.Outcome,
		Status:         string(status),
		ReservedAmount: reservation.Amount,
		ChargedAmount:  charge,
		ReleasedAmount: released,
		Currency:       reservation.Currency,
		Reason:         request.Reason,
		IdempotencyKey: request.IdempotencyKey,
		ActorID:        actorID,
		SettledAt:      now,
	}
	if request.Outcome == OutcomeDegraded {
		settlement.DiscountAmount = released
	}
	l.settlements[settlementID] = settlement
	if request.IdempotencyKey != "" {
		l.settlementKeys[request.IdempotencyKey] = settlementID
	}

	l.auditEvent(AuditEvent{
		Type:          "reservation.settled",
		AccountID:     reservation.AccountID,
		ReservationID: reservationID,
		SettlementID:  settlementID,
		ActorID:       actorID,
		Source:        reservation.Source,
		Amount:        charge,
		Details: map[string]any{
			"outcome":         string(request.Outcome),
			"reserved_amount": reservation.Amount,
			"charged_amount":  charge,
			"released_amount": released,
			"reason":          request.Reason,
			"idempotency_key": request.IdempotencyKey,
		},
	})
	return settlement, nil
}

func (l *Ledger) ListSettlements(accountID string, outcome Outcome) []Settlement {
	l.mu.RLock()
	defer l.mu.RUnlock()
	settlements := make([]Settlement, 0, len(l.settlements))
	for _, settlement := range l.settlements {
		if accountID != "" && settlement.AccountID != accountID {
			continue
		}
		if outcome != "" && settlement.Outcome != outcome {
			continue
		}
		settlements = append(settlements, settlement)
	}
	sort.Slice(settlements, func(i, j int) bool {
		return settlements[i].SettledAt.Before(settlements[j].SettledAt)
	})
	return settlements
}

func (l *Ledger) ReleaseExpired(now time.Time) ([]Reservation, error) {
	if now.IsZero() {
		now = l.now()
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	released := make([]Reservation, 0)
	for id, reservation := range l.reservations {
		if reservation.Status != StatusReserved || reservation.ExpiresAt.After(now) {
			continue
		}
		account := l.accounts[reservation.AccountID]
		account.Reserved -= reservation.Amount
		account.UpdatedAt = now
		l.accounts[reservation.AccountID] = account

		reservation.Status = StatusTimeoutReleased
		reservation.ReleasedAmount = reservation.Amount
		reservation.UpdatedAt = now
		l.reservations[id] = reservation
		released = append(released, reservation)

		l.auditEvent(AuditEvent{
			Type:          "reservation.timeout_released",
			AccountID:     reservation.AccountID,
			ReservationID: id,
			Source:        reservation.Source,
			Amount:        reservation.Amount,
			Details: map[string]any{
				"expires_at":      reservation.ExpiresAt,
				"released_amount": reservation.Amount,
				"reason":          "task_timeout",
				"task_id":         reservation.TaskID,
			},
		})
	}
	sort.Slice(released, func(i, j int) bool { return released[i].ExpiresAt.Before(released[j].ExpiresAt) })
	return released, nil
}

func (l *Ledger) RunTimeoutSweeper(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = l.ReleaseExpired(l.now())
		}
	}
}
