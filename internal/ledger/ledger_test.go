package ledger

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestLedger(t *testing.T) (*Ledger, string) {
	t.Helper()
	dir := t.TempDir()
	auditLog, err := NewAuditLog(filepath.Join(dir, "audit.jsonl"))
	if err != nil {
		t.Fatalf("create audit log: %v", err)
	}
	fixedNow := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	var sequence uint64
	store, err := New(
		WithAuditLog(auditLog),
		WithClock(func() time.Time { return fixedNow }),
		WithIDGenerator(func(prefix string) string {
			sequence++
			return deterministicID(prefix, sequence)
		}),
	)
	if err != nil {
		t.Fatalf("create ledger: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store, dir
}

func reserveForTest(t *testing.T, store *Ledger, accountID string, amount int64, key string) Reservation {
	t.Helper()
	reservation, err := store.Reserve(ReserveRequest{
		AccountID:      accountID,
		Amount:         amount,
		Currency:       CurrencyCNY,
		Source:         Source{Type: "test_request", ID: key},
		RequestID:      "req-" + key,
		IdempotencyKey: key,
		TTL:            time.Hour,
	})
	if err != nil {
		t.Fatalf("reserve %s: %v", key, err)
	}
	return reservation
}

func TestConcurrentReservationsCannotExceedCredit(t *testing.T) {
	store, _ := newTestLedger(t)
	if _, err := store.CreateAccount("conc", 10_000, CurrencyCNY); err != nil {
		t.Fatalf("create account: %v", err)
	}

	const requestCount = 50
	var waitGroup sync.WaitGroup
	var mu sync.Mutex
	accepted := make([]Reservation, 0, 10)
	rejected := 0
	start := make(chan struct{})

	for index := 0; index < requestCount; index++ {
		waitGroup.Add(1)
		go func(index int) {
			defer waitGroup.Done()
			<-start
			reservation, err := store.Reserve(ReserveRequest{
				AccountID:      "conc",
				Amount:         1_000,
				Source:         Source{Type: "concurrent_request", ID: fmt.Sprintf("worker-%02d", index)},
				RequestID:      fmt.Sprintf("conc-req-%02d", index),
				IdempotencyKey: fmt.Sprintf("conc-key-%02d", index),
				TTL:            time.Hour,
			})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if errors.Is(err, ErrCreditExhausted) {
					rejected++
					return
				}
				t.Errorf("unexpected reserve error: %v", err)
				return
			}
			accepted = append(accepted, reservation)
		}(index)
	}
	close(start)
	waitGroup.Wait()

	if len(accepted) != 10 {
		t.Fatalf("accepted reservations = %d, want 10", len(accepted))
	}
	if rejected != 40 {
		t.Fatalf("credit-exhausted rejections = %d, want 40", rejected)
	}
	account, err := store.GetAccount("conc")
	if err != nil {
		t.Fatalf("get account: %v", err)
	}
	if account.Reserved != 10_000 || account.Available() != 0 {
		t.Fatalf("account totals reserved=%d available=%d", account.Reserved, account.Available())
	}
	report, err := store.Occupancy("conc")
	if err != nil {
		t.Fatalf("occupancy: %v", err)
	}
	if report.ActiveReservationCount != 10 || report.ActiveReservationAmount != 10_000 {
		t.Fatalf("occupancy active count=%d amount=%d", report.ActiveReservationCount, report.ActiveReservationAmount)
	}
	if len(report.SourceGroups) != 10 {
		t.Fatalf("source groups = %d, want one per accepted worker", len(report.SourceGroups))
	}
}

func TestReservationIdempotencyKeyReturnsSameOccupation(t *testing.T) {
	store, _ := newTestLedger(t)
	if _, err := store.CreateAccount("acct", 10_000, CurrencyCNY); err != nil {
		t.Fatalf("create account: %v", err)
	}
	first := reserveForTest(t, store, "acct", 1_000, "same-key")
	second, err := store.Reserve(ReserveRequest{AccountID: "acct", Amount: 1_000, IdempotencyKey: "same-key"})
	if err != nil {
		t.Fatalf("repeat reserve: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("idempotent reservation IDs differ: %s vs %s", first.ID, second.ID)
	}
	account, _ := store.GetAccount("acct")
	if account.Reserved != 1_000 {
		t.Fatalf("reserved = %d, want only one occupation", account.Reserved)
	}
}

func TestSettlementOutcomesReleaseCorrectAmounts(t *testing.T) {
	store, _ := newTestLedger(t)
	if _, err := store.CreateAccount("acct", 100_000, CurrencyCNY); err != nil {
		t.Fatalf("create account: %v", err)
	}
	specs := []struct {
		outcome  Outcome
		reserved int64
		charge   int64
		status   ReservationStatus
	}{
		{OutcomeSuccess, 10_000, 8_600, StatusSettledSuccess},
		{OutcomeFailed, 5_000, 0, StatusSettledFailed},
		{OutcomeCanceled, 4_000, 0, StatusSettledCanceled},
		{OutcomeDegraded, 8_000, 3_200, StatusSettledDegraded},
	}

	for index, spec := range specs {
		key := fmt.Sprintf("settle-case-%d", index)
		reservation := reserveForTest(t, store, "acct", spec.reserved, key)
		charge := spec.charge
		settlement, err := store.Settle(SettleRequest{
			ReservationID:  reservation.ID,
			Outcome:        spec.outcome,
			ChargeAmount:   &charge,
			ActorID:        "tester",
			IdempotencyKey: "settlement-key-" + key,
			Reason:         string(spec.outcome),
		})
		if err != nil {
			t.Fatalf("settle %s: %v", spec.outcome, err)
		}
		if settlement.ChargedAmount != spec.charge || settlement.ReleasedAmount != spec.reserved-spec.charge {
			t.Fatalf("settlement amounts charge=%d released=%d", settlement.ChargedAmount, settlement.ReleasedAmount)
		}
		updated, err := store.GetReservation(reservation.ID)
		if err != nil {
			t.Fatalf("get settled reservation: %v", err)
		}
		if updated.Status != spec.status || updated.SettlementID == "" {
			t.Fatalf("reservation status=%s settlement=%q", updated.Status, updated.SettlementID)
		}

		replayed, err := store.Settle(SettleRequest{
			ReservationID:  reservation.ID,
			Outcome:        spec.outcome,
			ChargeAmount:   &charge,
			IdempotencyKey: "settlement-key-" + key,
		})
		if err != nil {
			t.Fatalf("replay settlement: %v", err)
		}
		if replayed.ID != settlement.ID {
			t.Fatalf("settlement replay created new ID %s vs %s", replayed.ID, settlement.ID)
		}
	}

	account, _ := store.GetAccount("acct")
	if account.Reserved != 0 {
		t.Fatalf("reserved after settlements = %d, want 0", account.Reserved)
	}
	if account.Charged != 11_800 {
		t.Fatalf("charged = %d, want 11800", account.Charged)
	}
	if account.Available() != 88_200 {
		t.Fatalf("available = %d, want 88200", account.Available())
	}

	reservation := reserveForTest(t, store, "acct", 1_000, "double-settle")
	first, err := store.Settle(SettleRequest{ReservationID: reservation.ID, Outcome: OutcomeSuccess})
	if err != nil {
		t.Fatalf("default success settlement: %v", err)
	}
	if first.ChargedAmount != 1_000 || first.ReleasedAmount != 0 {
		t.Fatalf("default success amounts charge=%d released=%d", first.ChargedAmount, first.ReleasedAmount)
	}
	if _, err := store.Settle(SettleRequest{ReservationID: reservation.ID, Outcome: OutcomeFailed}); !errors.Is(err, ErrReservationNotOpen) {
		t.Fatalf("second settle error = %v, want ErrReservationNotOpen", err)
	}
}

func TestTimeoutReleaseKeepsReservationAndAudit(t *testing.T) {
	store, dir := newTestLedger(t)
	if _, err := store.CreateAccount("acct", 10_000, CurrencyCNY); err != nil {
		t.Fatalf("create account: %v", err)
	}
	expiresAt := time.Date(2026, 12, 5, 7, 0, 0, 0, time.UTC)
	reservation, err := store.Reserve(ReserveRequest{
		AccountID:      "acct",
		Amount:         3_000,
		Source:         Source{Type: "task", ID: "timeout-task"},
		TaskID:         "timeout-task",
		IdempotencyKey: "timeout-reservation",
		ExpiresAt:      &expiresAt,
	})
	if err != nil {
		t.Fatalf("reserve expired request: %v", err)
	}

	released, err := store.ReleaseExpired(time.Date(2026, 12, 5, 7, 1, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("release expired: %v", err)
	}
	if len(released) != 1 || released[0].ID != reservation.ID {
		t.Fatalf("released = %+v, want reservation %s", released, reservation.ID)
	}
	updated, err := store.GetReservation(reservation.ID)
	if err != nil {
		t.Fatalf("get released reservation: %v", err)
	}
	if updated.Status != StatusTimeoutReleased || updated.ReleasedAmount != 3_000 {
		t.Fatalf("unexpected released reservation: %+v", updated)
	}
	account, _ := store.GetAccount("acct")
	if account.Reserved != 0 || account.Available() != 10_000 {
		t.Fatalf("account after timeout reserved=%d available=%d", account.Reserved, account.Available())
	}

	foundAudit := false
	for _, event := range store.ListAudit() {
		if event.Type == "reservation.timeout_released" && event.ReservationID == reservation.ID {
			foundAudit = true
			if event.Amount != 3_000 || event.Details["task_id"] != "timeout-task" {
				t.Fatalf("timeout audit details incomplete: %+v", event)
			}
		}
	}
	if !foundAudit {
		t.Fatal("timeout release audit event not found")
	}
	auditBytes, err := os.ReadFile(filepath.Join(dir, "audit.jsonl"))
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	if !strings.Contains(string(auditBytes), "reservation.timeout_released") {
		t.Fatal("audit JSONL file does not retain timeout release")
	}

	second, err := store.ReleaseExpired(time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC))
	if err != nil || len(second) != 0 {
		t.Fatalf("second sweep released=%d err=%v", len(second), err)
	}
}
