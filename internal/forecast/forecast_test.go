package forecast_test

import (
	"testing"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/forecast"
	"usageforecast/internal/mock"
)

func testBook() domain.PriceBook {
	tools := func() []domain.ToolPrice {
		return []domain.ToolPrice{
			{Kind: "builtin", PerCall: 0.002},
			{Kind: "external", PerCall: 0.015},
			{Kind: "mcp", PerCall: 0.008},
		}
	}
	return domain.PriceBook{
		Version: "test-pv", Currency: "CNY",
		Models: []domain.ModelPrice{
			{ModelID: "gpt-4o", DisplayName: "GPT-4o", InputPer1M: 18, OutputPer1M: 72, CacheWritePer1M: 22.5, CacheReadPer1M: 2.7, ToolPrices: tools()},
			{ModelID: "claude-sonnet-4", DisplayName: "Claude", InputPer1M: 15, OutputPer1M: 75, CacheWritePer1M: 18.75, CacheReadPer1M: 1.5, ToolPrices: tools()},
			{ModelID: "deepseek-chat", DisplayName: "DeepSeek", InputPer1M: 2, OutputPer1M: 8, CacheWritePer1M: 2.5, CacheReadPer1M: 0.5, ToolPrices: tools()},
		},
	}
}

func testBudgets() domain.BudgetDoc {
	return domain.BudgetDoc{Currency: "CNY", CycleDays: 30, Entries: []domain.BudgetEntry{
		{ID: "T", Scope: "total", Low: 0, High: 1_000_000},
		{ID: "FA", Scope: "feature", Ref: "agent", Low: 0, High: 1_000_000},
		{ID: "S1", Scope: "slice", Ref: "agent|gpt-4o|ctx_256k", Low: 0, High: 1_000_000},
	}}
}

func baseInput(t *testing.T) forecast.BuildInput {
	t.Helper()
	h := mock.GenerateHistory(42)
	scenarios, cv := mock.TrafficScenarios(h, 42)
	keys := make([]domain.SliceKey, 0, 48)
	for _, s := range h.Samples[0].Slices {
		keys = append(keys, s.Key)
	}
	return forecast.BuildInput{
		RunID: "test-run", Now: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
		History: h, CycleID: "2026-12", CycleStart: mock.NextCycleStart, CycleDays: 30,
		Book: testBook(), Budgets: testBudgets(),
		Traffic:   forecast.ResolveTraffic(domain.TrafficVersionLog{}, keys),
		Scenarios: scenarios, VolatilityCV: cv, TrafficShock: 0.15,
	}
}

func TestBuildInvariants(t *testing.T) {
	res, err := forecast.Build(baseInput(t))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(res.Slices) != 48 {
		t.Fatalf("slices = %d, want 48", len(res.Slices))
	}
	if res.Disclaimer == "" || res.PriceVersion != "test-pv" {
		t.Fatalf("missing disclaimer/version: %+v", res)
	}
	for _, s := range res.Slices {
		checkOrdered(t, s.Key.Key(), "total", s.Cost.TotalCost)
		checkOrdered(t, s.Key.Key(), "tokens", s.UncachedInputTokens)
		catSum := s.Cost.TokenCost.Base + s.Cost.CacheCost.Base + s.Cost.ToolCost.Base
		if d := catSum - s.Cost.TotalCost.Base; d > 0.01 || d < -0.01 {
			t.Fatalf("%s category sum mismatch", s.Key.Key())
		}
		if s.Cost.TotalCost.Base <= 0 {
			t.Fatalf("%s total cost not positive", s.Key.Key())
		}
	}
	// Totals equal the sum of slices within rounding.
	var sumBase float64
	for _, s := range res.Slices {
		sumBase += s.Cost.TotalCost.Base
	}
	if d := sumBase - res.Totals.Cost.TotalCost.Base; d > 0.05 || d < -0.05 {
		t.Fatalf("totals base %.4f != slice sum %.4f", res.Totals.Cost.TotalCost.Base, sumBase)
	}
	if len(res.Sensitivity.Rows) != 7 {
		t.Fatalf("sensitivity rows = %d", len(res.Sensitivity.Rows))
	}
	for _, row := range res.Sensitivity.Rows {
		want := res.Totals.Cost.TotalCost.Base * row.Scenario.Multiplier
		if row.TotalCost.Base < want-0.05 || row.TotalCost.Base > want+0.05 {
			t.Fatalf("sensitivity row %s not linear", row.Scenario.ID)
		}
	}
	if len(res.Budget) != 3 {
		t.Fatalf("budget evals = %d", len(res.Budget))
	}
	for _, e := range res.Budget {
		if e.Status != domain.BudgetWithin {
			t.Fatalf("test budgets are huge; got status %s for %s", e.Status, e.EntryID)
		}
	}
}

func checkOrdered(t *testing.T, key, name string, r domain.Range) {
	t.Helper()
	if r.Low > r.Base+1e-6 || r.Base > r.High+1e-6 || r.Low < 0 {
		t.Fatalf("%s %s range invalid: %+v", key, name, r)
	}
}

func TestResolveTrafficScopesAndLatestWins(t *testing.T) {
	keys := []domain.SliceKey{
		{FeatureID: "agent", ModelID: "gpt-4o", ContextTier: "ctx_8k"},
		{FeatureID: "chat", ModelID: "deepseek-chat", ContextTier: "ctx_256k"},
	}
	log := domain.TrafficVersionLog{Adjustments: []domain.TrafficAdjustment{
		{VersionID: "tv-baseline", Scope: "all", Factor: 1, Source: "baseline"},
		{VersionID: "tv-chat-1", Scope: "feature:chat", Factor: 1.10},
		{VersionID: "tv-chat-2", Scope: "feature:chat", Factor: 1.20}, // later wins at same scope
		{VersionID: "tv-agent", Scope: "feature:agent", Factor: 1.12},
		{VersionID: "tv-gpt", Scope: "model:gpt-4o", Factor: 1.05},
		{VersionID: "tv-slice", Scope: "slice:agent|gpt-4o|ctx_8k", Factor: 0.9},
	}}
	res := forecast.ResolveTraffic(log, keys)
	agent := res["agent|gpt-4o|ctx_8k"]
	want := 1.12 * 1.05 * 0.9
	if !almost(agent.Factor, want, 1e-9) {
		t.Fatalf("agent factor = %.6f want %.6f", agent.Factor, want)
	}
	if len(agent.VersionIDs) != 3 {
		t.Fatalf("agent version ids = %v", agent.VersionIDs)
	}
	chat := res["chat|deepseek-chat|ctx_256k"]
	if !almost(chat.Factor, 1.20, 1e-9) {
		t.Fatalf("chat factor = %.3f want 1.20 (latest same-scope)", chat.Factor)
	}
	if len(chat.VersionIDs) != 1 || chat.VersionIDs[0] != "tv-chat-2" {
		t.Fatalf("chat ids = %v", chat.VersionIDs)
	}
}

func TestCorrectionsScaleOnlyDeviationFactors(t *testing.T) {
	in := baseInput(t)
	before, err := forecast.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	targetKey := "agent|gpt-4o|ctx_8k"
	var beforeOut float64
	for _, s := range before.Slices {
		if s.Key.Key() == targetKey {
			beforeOut = s.OutputTokens.Base
		}
	}
	in.Corrections = []domain.Correction{{
		Key: targetKey, BatchID: "BF-T",
		Factors: map[string]float64{domain.MetricOutputTokens: 1.1},
	}}
	after, err := forecast.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range after.Slices {
		if s.Key.Key() == targetKey {
			if !almost(s.OutputTokens.Base, beforeOut*1.1, 1.0) {
				t.Fatalf("corrected output %.2f vs expected %.2f", s.OutputTokens.Base, beforeOut*1.1)
			}
			if s.CorrectionFactors[domain.MetricOutputTokens] != 1.1 || s.CorrectionNote == "" {
				t.Fatalf("correction provenance missing: %+v", s.CorrectionFactors)
			}
			if s.Cost.OutputCost.Base <= 0 {
				t.Fatal("cost should be recomputed after correction")
			}
		} else if s.CorrectionNote != "" {
			t.Fatalf("unexpected correction on %s", s.Key.Key())
		}
	}
}

func TestEvaluateBudgetStatuses(t *testing.T) {
	cases := []struct {
		name   string
		entry  domain.BudgetEntry
		fc     domain.Range
		status string
	}{
		{"within", domain.BudgetEntry{High: 100}, domain.Range{Base: 80, High: 90}, domain.BudgetWithin},
		{"at_risk", domain.BudgetEntry{High: 100}, domain.Range{Base: 95, High: 110}, domain.BudgetAtRisk},
		{"over", domain.BudgetEntry{High: 100}, domain.Range{Base: 120, High: 130}, domain.BudgetOver},
	}
	for _, tc := range cases {
		got := forecast.Evaluate(tc.entry, tc.fc)
		if got.Status != tc.status {
			t.Fatalf("%s: status=%s want %s", tc.name, got.Status, tc.status)
		}
	}
}

func TestBuildRejectsInvalidBook(t *testing.T) {
	in := baseInput(t)
	in.Book.Version = ""
	if _, err := forecast.Build(in); err == nil {
		t.Fatal("expected validation error for empty version")
	}
}

func almost(a, b, tol float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= tol
}
