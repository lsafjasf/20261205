package budget

import (
	"testing"
	"time"
)

func findCat(t *testing.T, r Report, c Category) CategoryStat {
	t.Helper()
	for _, stat := range r.Categories {
		if stat.Category == c {
			return stat
		}
	}
	t.Fatalf("category %s missing", c)
	return CategoryStat{}
}

func approx(got, want, tol float64) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d <= tol
}

func TestSnapshotCategoriesAndAvailability(t *testing.T) {
	l := NewLedger()
	now := time.Now()

	l.RecordInvoke(InvokeRecord{RequestID: "r-timeout", Scenario: "timeout", Outcome: "failed", Category: CategoryTimeout, Attempts: 1, LatencyMS: 150, Message: "deadline"})
	l.RecordInvoke(InvokeRecord{RequestID: "r-schema", Scenario: "schema", Outcome: "failed", Category: CategorySchema, Attempts: 1, Message: "bad schema"})
	l.RecordInvoke(InvokeRecord{RequestID: "r-cancel", Scenario: "cancel", Outcome: "canceled", Category: CategoryCancel, Attempts: 1, LatencyMS: 60, Message: "canceled"})
	l.RecordInvoke(InvokeRecord{RequestID: "r-exhaust", Scenario: "retry_exhaust", Outcome: "failed", Category: CategoryRetry, Attempts: 3, Retries: 2, Message: "503 x3"})
	l.RecordInvoke(InvokeRecord{RequestID: "r-flaky", Scenario: "retry_flaky", Outcome: "success", Attempts: 3, Retries: 2, LatencyMS: 130, Message: "recovered"})
	l.RecordInvoke(InvokeRecord{RequestID: "r-fallback", Scenario: "probe", Outcome: "success", Attempts: 1, Degraded: true, Message: "fallback"})
	l.RecordCircuitReject("r-reject", "open")

	r := l.Snapshot(now)

	if r.Total != 6 {
		t.Errorf("Total = %d, want 6", r.Total)
	}
	if r.Received != 7 {
		t.Errorf("Received = %d, want 7 (6 terminal + 1 reject)", r.Received)
	}
	if r.Success != 2 || r.Canceled != 1 || r.Failed != 3 {
		t.Errorf("success/canceled/failed = %d/%d/%d, want 2/1/3", r.Success, r.Canceled, r.Failed)
	}
	if r.RetryRecovered != 1 {
		t.Errorf("RetryRecovered = %d, want 1", r.RetryRecovered)
	}
	if r.DegradedServed != 1 {
		t.Errorf("DegradedServed = %d, want 1", r.DegradedServed)
	}
	if r.CircuitRejects != 1 {
		t.Errorf("CircuitRejects = %d, want 1", r.CircuitRejects)
	}
	if r.BudgetConsumed != 3 {
		t.Errorf("BudgetConsumed = %d, want 3 (retry/timeout/schema)", r.BudgetConsumed)
	}
	if got := r.AvailabilityOverall; !approx(got, 2.0/6.0, 1e-9) {
		t.Errorf("AvailabilityOverall = %v, want 0.3333", got)
	}
	if got := r.AvailabilitySLO; !approx(got, 2.0/5.0, 1e-9) {
		t.Errorf("AvailabilitySLO = %v, want 0.4 (cancel excluded)", got)
	}
	if got := r.BudgetAllowed; !approx(got, 0.01*5, 1e-9) {
		t.Errorf("BudgetAllowed = %v, want 0.05", got)
	}
	if r.BudgetStatus != BudgetStatusExhausted {
		t.Errorf("BudgetStatus = %q, want exhausted", r.BudgetStatus)
	}

	retry := findCat(t, r, CategoryRetry)
	if retry.Terminal != 1 || retry.BudgetUnits != 1 || retry.RetryAttempts != 4 {
		t.Errorf("retry stat = %+v, want terminal 1 units 1 retryAttempts 4", retry)
	}
	timeout := findCat(t, r, CategoryTimeout)
	if timeout.Terminal != 1 || timeout.BudgetUnits != 1 || timeout.ImpactPP <= 0 {
		t.Errorf("timeout stat = %+v", timeout)
	}
	schema := findCat(t, r, CategorySchema)
	if schema.Terminal != 1 || schema.BudgetUnits != 1 {
		t.Errorf("schema stat = %+v", schema)
	}
	cancel := findCat(t, r, CategoryCancel)
	if cancel.Terminal != 1 || cancel.BudgetUnits != 0 {
		t.Errorf("cancel stat = %+v, want terminal 1 units 0", cancel)
	}
	if len(r.Categories) != 4 {
		t.Fatalf("categories = %d, want 4", len(r.Categories))
	}
	if len(r.ImpactSummary) < 2 {
		t.Errorf("ImpactSummary lines = %d, want >=2", len(r.ImpactSummary))
	}
	if len(r.Recent) == 0 || r.Recent[0].ID < r.Recent[len(r.Recent)-1].ID {
		t.Errorf("Recent must be newest-first")
	}
}

func TestWindowPrunesOldEvents(t *testing.T) {
	current := time.Unix(1_700_000_000, 0)
	l := NewLedger()
	l.SetClock(func() time.Time { return current })

	l.RecordInvoke(InvokeRecord{RequestID: "old", Outcome: "failed", Category: CategoryTimeout, Message: "old"})
	current = current.Add(Window + time.Minute)
	l.RecordInvoke(InvokeRecord{RequestID: "new", Outcome: "success", Message: "new"})

	r := l.Snapshot(current)
	if r.Total != 1 || r.Success != 1 {
		t.Errorf("after window advance total=%d success=%d, want only the new event", r.Total, r.Success)
	}
}

func TestEmptyReport(t *testing.T) {
	r := NewLedger().Snapshot(time.Now())
	if r.Total != 0 || r.BudgetStatus != BudgetStatusHealthy {
		t.Errorf("empty report status = %q total %d", r.BudgetStatus, r.Total)
	}
	if len(r.Categories) != 4 || len(r.ImpactSummary) != 1 {
		t.Errorf("empty report categories/summary = %d/%d", len(r.Categories), len(r.ImpactSummary))
	}
}
