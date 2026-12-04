package recompute_test

import (
	"path/filepath"
	"testing"
	"time"

	"costattribution/internal/budget"
	"costattribution/internal/domain"
	"costattribution/internal/pricing"
	"costattribution/internal/recompute"
	"costattribution/internal/testutil"
)

func newRunner(t *testing.T) *recompute.Runner {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	runner, err := recompute.NewRunner(path)
	if err != nil {
		t.Fatal(err)
	}
	runner.Now = func() time.Time { return testutil.At("2026-03-02T00:00:00Z") }
	return runner
}

func TestSnapshotsReuseUnchangedPeriods(t *testing.T) {
	runner := newRunner(t)
	inputs := testutil.Inputs(testutil.At("2026-03-01T00:00:00Z"))

	first, err := runner.Analyze(inputs, "2026-01", "2026-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Recompute.RecomputedPeriods) != 2 {
		t.Fatalf("first run should build both periods: %+v", first.Recompute)
	}

	second, err := runner.Analyze(inputs, "2026-01", "2026-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Recompute.RecomputedPeriods) != 0 || len(second.Recompute.ReusedPeriods) != 2 {
		t.Fatalf("unchanged inputs should reuse both: %+v", second.Recompute)
	}
	if second.Periods[0].Totals.TotalCost != first.Periods[0].Totals.TotalCost {
		t.Fatal("reused snapshot changed its result")
	}
}

func TestPriceChangeRecomputesOnlyAffectedMonth(t *testing.T) {
	runner := newRunner(t)
	inputs := testutil.Inputs(testutil.At("2026-03-01T00:00:00Z"))
	if _, err := runner.Analyze(inputs, "2026-01", "2026-02"); err != nil {
		t.Fatal(err)
	}

	newData := testutil.PriceCatalog()
	newData.Versions[1].Models["alpha-1"] = domain.ModelPrice{
		Currency: "USD", InputPer1K: 5, OutputPer1K: 18, CacheReadPer1K: 2, CacheWritePer1K: 6,
	}
	catalog, err := pricing.New(newData)
	if err != nil {
		t.Fatal(err)
	}
	inputs.Prices = catalog
	changed, err := runner.Analyze(inputs, "2026-01", "2026-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(changed.Recompute.RecomputedPeriods) != 1 || changed.Recompute.RecomputedPeriods[0] != "2026-02" {
		t.Fatalf("only February should be recomputed: %+v", changed.Recompute)
	}
	if len(changed.Recompute.ReusedPeriods) != 1 || changed.Recompute.ReusedPeriods[0] != "2026-01" {
		t.Fatalf("January should be reused: %+v", changed.Recompute)
	}
	if len(changed.Recompute.AffectedIntervals) != 1 ||
		changed.Recompute.AffectedIntervals[0].From.Format("2006-01-02") != "2026-02-01" {
		t.Fatalf("affected interval should start in February: %+v", changed.Recompute.AffectedIntervals)
	}
}

func TestBudgetChangeRecomputesOnlyAffectedMonth(t *testing.T) {
	runner := newRunner(t)
	inputs := testutil.Inputs(testutil.At("2026-03-01T00:00:00Z"))
	if _, err := runner.Analyze(inputs, "2026-01", "2026-02"); err != nil {
		t.Fatal(err)
	}

	budgets := testutil.Budgets()
	budgets[1].Amount = 20
	resolver, err := budget.New(budgets)
	if err != nil {
		t.Fatal(err)
	}
	inputs.Budgets = resolver
	changed, err := runner.Analyze(inputs, "2026-01", "2026-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(changed.Recompute.RecomputedPeriods) != 1 || changed.Recompute.RecomputedPeriods[0] != "2026-02" {
		t.Fatalf("only February should be recomputed: %+v", changed.Recompute)
	}
	if len(changed.Recompute.ReusedPeriods) != 1 || changed.Recompute.ReusedPeriods[0] != "2026-01" {
		t.Fatalf("January should be reused: %+v", changed.Recompute)
	}
}

func TestNewEventRecomputesOnlyItsMonth(t *testing.T) {
	runner := newRunner(t)
	inputs := testutil.Inputs(testutil.At("2026-03-01T00:00:00Z"))
	if _, err := runner.Analyze(inputs, "2026-01", "2026-02"); err != nil {
		t.Fatal(err)
	}
	inputs.Events = append(inputs.Events,
		testutil.Model("e-jan-new", "2026-01-25T10:00:00Z", "search", "growth", "acme", "alpha-1", 100, 50, 0, 0, ""))
	changed, err := runner.Analyze(inputs, "2026-01", "2026-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(changed.Recompute.RecomputedPeriods) != 1 || changed.Recompute.RecomputedPeriods[0] != "2026-01" {
		t.Fatalf("only January should be recomputed: %+v", changed.Recompute)
	}
	if len(changed.Recompute.ReusedPeriods) != 1 || changed.Recompute.ReusedPeriods[0] != "2026-02" {
		t.Fatalf("February should be reused: %+v", changed.Recompute)
	}
}
