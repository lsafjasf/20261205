package verify_test

import (
	"testing"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/forecast"
	"usageforecast/internal/mock"
	"usageforecast/internal/verify"
)

func checkedResult(t *testing.T) *domain.Result {
	t.Helper()
	h := mock.GenerateHistory(42)
	scenarios, cv := mock.TrafficScenarios(h, 42)
	tools := []domain.ToolPrice{{Kind: "builtin", PerCall: .002}, {Kind: "external", PerCall: .015}, {Kind: "mcp", PerCall: .008}}
	book := domain.PriceBook{Version: "pv-v", Models: []domain.ModelPrice{
		{ModelID: "gpt-4o", InputPer1M: 18, OutputPer1M: 72, CacheWritePer1M: 22.5, CacheReadPer1M: 2.7, ToolPrices: tools},
		{ModelID: "claude-sonnet-4", InputPer1M: 15, OutputPer1M: 75, CacheWritePer1M: 18.75, CacheReadPer1M: 1.5, ToolPrices: tools},
		{ModelID: "deepseek-chat", InputPer1M: 2, OutputPer1M: 8, CacheWritePer1M: 2.5, CacheReadPer1M: .5, ToolPrices: tools},
	}}
	res, err := forecast.Build(forecast.BuildInput{
		RunID: "v", Now: time.Now(), History: h, CycleID: "2026-12",
		CycleStart: mock.NextCycleStart, CycleDays: 30, Book: book,
		Budgets:   domain.BudgetDoc{Entries: []domain.BudgetEntry{{ID: "T", Scope: "total", High: 1e9}}},
		Scenarios: scenarios, VolatilityCV: cv,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestCheckPassesForBuiltResult(t *testing.T) {
	rep, err := verify.Check(checkedResult(t))
	if err != nil {
		t.Fatalf("unexpected verify error: %v", err)
	}
	if rep.Slices != 48 || rep.CostChecks != 48 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestCheckCatchesTamperedCost(t *testing.T) {
	res := checkedResult(t)
	res.Slices[0].Cost.TotalCost.Base *= 1.9
	if _, err := verify.Check(res); err == nil {
		t.Fatal("expected verification failure after cost tampering")
	}
}

func TestCheckCatchesBadInterval(t *testing.T) {
	res := checkedResult(t)
	res.Slices[0].Requests = domain.Range{Low: 100, Base: 50, High: 200}
	if _, err := verify.Check(res); err == nil {
		t.Fatal("expected interval ordering failure")
	}
}
