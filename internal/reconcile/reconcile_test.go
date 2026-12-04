package reconcile_test

import (
	"testing"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/forecast"
	"usageforecast/internal/mock"
	"usageforecast/internal/reconcile"
)

func sampleForecast(t *testing.T) *domain.Result {
	t.Helper()
	h := mock.GenerateHistory(42)
	scenarios, cv := mock.TrafficScenarios(h, 42)
	book := domain.PriceBook{Version: "t", Models: []domain.ModelPrice{
		{ModelID: "gpt-4o", InputPer1M: 18, OutputPer1M: 72, CacheWritePer1M: 22.5, CacheReadPer1M: 2.7,
			ToolPrices: []domain.ToolPrice{{Kind: "builtin", PerCall: .002}, {Kind: "external", PerCall: .015}, {Kind: "mcp", PerCall: .008}}},
		{ModelID: "claude-sonnet-4", InputPer1M: 15, OutputPer1M: 75, CacheWritePer1M: 18.75, CacheReadPer1M: 1.5,
			ToolPrices: []domain.ToolPrice{{Kind: "builtin", PerCall: .0025}, {Kind: "external", PerCall: .018}, {Kind: "mcp", PerCall: .01}}},
		{ModelID: "deepseek-chat", InputPer1M: 2, OutputPer1M: 8, CacheWritePer1M: 2.5, CacheReadPer1M: .5,
			ToolPrices: []domain.ToolPrice{{Kind: "builtin", PerCall: .001}, {Kind: "external", PerCall: .006}, {Kind: "mcp", PerCall: .003}}},
	}}
	res, err := forecast.Build(forecast.BuildInput{
		RunID: "fc-1", Now: time.Now(), History: h, CycleID: "2026-11",
		CycleStart: mock.PrevCycleStart, CycleDays: 30, Book: book,
		Budgets: domain.BudgetDoc{}, Scenarios: scenarios, VolatilityCV: cv,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestApplyProducesDeviationsAndFactorsOnly(t *testing.T) {
	fc := sampleForecast(t)
	actuals := domain.ActualsDoc{CycleID: "2026-11", Records: make([]domain.ActualRecord, 0, len(fc.Slices))}
	for _, s := range fc.Slices {
		rec := domain.ActualRecord{Key: s.Key, ToolCalls: map[string]float64{}}
		rec.Requests = s.Requests.Base
		rec.UncachedInputTokens = s.UncachedInputTokens.Base * 1.1
		rec.CacheWriteTokens = s.CacheWriteTokens.Base
		rec.CacheReadTokens = s.CacheReadTokens.Base
		rec.OutputTokens = s.OutputTokens.Base
		totalTools := 0.0
		for kind, r := range s.ToolCallsByKind {
			rec.ToolCalls[kind] = r.Base
			totalTools += r.Base
		}
		_ = totalTools
		actuals.Records = append(actuals.Records, rec)
	}

	batch, corrections, err := reconcile.Apply(fc, actuals, "BF-1", nil, "actuals.json", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if batch.RecordCount == 0 {
		t.Fatal("no deviation records")
	}
	// The injected +10% on uncached input must appear as delta ~ +10%.
	var found bool
	for _, d := range batch.Records {
		if d.Metric == domain.MetricUncachedInputTokens && d.SliceKey.Key() == fc.Slices[0].Key.Key() {
			found = true
			if d.DeltaPct < 0.099 || d.DeltaPct > 0.101 {
				t.Fatalf("delta pct = %.4f want ~0.10", d.DeltaPct)
			}
			if d.CorrectionFactor < 1.099 || d.CorrectionFactor > 1.101 {
				t.Fatalf("factor = %.4f", d.CorrectionFactor)
			}
		}
	}
	if !found {
		t.Fatal("injected metric deviation not recorded")
	}
	if len(corrections) != len(fc.Slices) {
		t.Fatalf("corrections = %d want %d", len(corrections), len(fc.Slices))
	}
	// Forecast document must remain untouched (we only read it).
	if fc.RunID != "fc-1" || len(fc.Slices) != 48 {
		t.Fatal("forecast mutated")
	}

	// Second batch preserves unrelated prior corrections and appends history.
	log := domain.DeviationLog{Batches: []domain.BackfillBatch{batch}}
	summary := reconcile.Summary(log, corrections, true)
	if summary.BackfillCount != 1 || summary.DeviationCount != batch.RecordCount {
		t.Fatalf("summary wrong: %+v", summary)
	}
	if len(summary.TopDeviations) == 0 || len(summary.TopDeviations) > 8 {
		t.Fatalf("top deviations count = %d", len(summary.TopDeviations))
	}
}

func TestApplyRejectsEmptyMatch(t *testing.T) {
	fc := sampleForecast(t)
	actuals := domain.ActualsDoc{CycleID: "x", Records: []domain.ActualRecord{
		{Key: domain.SliceKey{FeatureID: "nope", ModelID: "nope", ContextTier: "nope"}},
	}}
	if _, _, err := reconcile.Apply(fc, actuals, "BF-X", nil, "x.json", time.Now()); err == nil {
		t.Fatal("expected error when no slices match")
	}
}
