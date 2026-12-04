package report_test

import (
	"strings"
	"testing"

	"costattribution/internal/domain"
	"costattribution/internal/period"
	"costattribution/internal/report"
	"costattribution/internal/testutil"
)

func buildPeriod(t *testing.T, key string) report.PeriodReport {
	t.Helper()
	p, err := period.Parse(key)
	if err != nil {
		t.Fatal(err)
	}
	builder, err := report.NewBuilder(testutil.Inputs(testutil.At("2026-03-01T00:00:00Z")))
	if err != nil {
		t.Fatal(err)
	}
	return builder.Build(p)
}

func TestAttributionAndMissingCosts(t *testing.T) {
	jan := buildPeriod(t, "2026-01")
	if jan.EventCount != 5 {
		t.Fatalf("expected 5 January events, got %d", jan.EventCount)
	}
	if jan.Totals.Complete || jan.Totals.MissingEvents != 1 {
		t.Fatalf("January must expose its missing model price: %+v", jan.Totals)
	}
	if len(jan.Missing) != 1 || !strings.Contains(jan.Missing[0].Reason, "gamma-3") {
		t.Fatalf("missing cost should identify gamma-3: %+v", jan.Missing)
	}
	if jan.Dimensions[domain.ScopeTeam]["legacy-support"] == nil {
		t.Fatal("approved manual rule attribution is missing")
	}
	if jan.Dimensions[domain.ScopeTeam]["legacy-support"].ManualRuleIDs[0] != "active-legacy-rule" {
		t.Fatal("manual rule id should be retained in the bucket")
	}
	for _, b := range jan.Dimensions[domain.ScopeCustomer] {
		if b.KnownEvents == 0 && b.MissingEvents == 0 {
			t.Fatal("unexpected empty customer bucket")
		}
	}
}

func TestBudgetMissingIsNullNotZero(t *testing.T) {
	jan := buildPeriod(t, "2026-01")
	growth := jan.Dimensions[domain.ScopeTeam]["growth"]
	if growth == nil || growth.Budget == nil || !growth.Budget.Known {
		t.Fatalf("growth budget should resolve: %+v", growth)
	}
	if growth.Budget.Amount == nil || *growth.Budget.Amount != 10 {
		t.Fatalf("growth budget amount mismatch: %+v", growth.Budget)
	}
	if growth.Budget.Variance != nil {
		t.Fatal("variance must be null when spend includes missing cost")
	}
	legacy := jan.Dimensions[domain.ScopeTeam]["legacy-support"]
	if legacy.Budget == nil || legacy.Budget.Known || legacy.Budget.Amount != nil || legacy.Budget.Variance != nil {
		t.Fatalf("missing budget must be explicit null, not zero: %+v", legacy.Budget)
	}
}

func TestCrossPeriodAdjustmentsBothSides(t *testing.T) {
	jan := buildPeriod(t, "2026-01")
	feb := buildPeriod(t, "2026-02")
	if jan.Totals.AdjustmentCost != -2 || feb.Totals.AdjustmentCost != 2 {
		t.Fatalf("adjustment sides mismatch: jan=%v feb=%v", jan.Totals.AdjustmentCost, feb.Totals.AdjustmentCost)
	}
	if len(jan.Adjustments) != 1 || jan.Adjustments[0].Delta != -2 ||
		!strings.Contains(jan.Adjustments[0].Explanation, "duplicate") {
		t.Fatalf("source adjustment line missing: %+v", jan.Adjustments)
	}
	if len(feb.Adjustments) != 1 || feb.Adjustments[0].Delta != 2 {
		t.Fatalf("target adjustment line missing: %+v", feb.Adjustments)
	}
	if jan.Dimensions[domain.ScopeTeam]["growth"].AdjustmentCost != -2 {
		t.Fatal("adjustment was not allocated to the team bucket")
	}
	for _, line := range jan.Adjustments {
		if line.ID == "adj-pending" {
			t.Fatal("pending adjustment must not be applied")
		}
	}
}

func TestRetryAndToolBreakdown(t *testing.T) {
	jan := buildPeriod(t, "2026-01")
	if jan.Totals.RetryAttempts != 1 || jan.Totals.RetryCost != 9 {
		t.Fatalf("retry breakdown mismatch: %+v", jan.Totals)
	}
	if jan.Totals.ToolCost != 0.04 {
		t.Fatalf("tool fee mismatch: %+v", jan.Totals)
	}
}
