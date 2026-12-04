package usage

import (
	"testing"
	"time"
)

func event(tenantID, id, function, model string, occurred time.Time, calls, input, output, cached, toolCost int64) Event {
	return Event{
		ID:             id,
		TenantID:       tenantID,
		OccurredAt:     occurred,
		ReceivedAt:     occurred.Add(time.Minute),
		Function:       function,
		Model:          model,
		Calls:          calls,
		InputTokens:    input,
		OutputTokens:   output,
		CachedTokens:   cached,
		ToolCalls:      0,
		ToolCostMicros: toolCost,
	}
}

func TestAggregateEventsByDateFunctionModelAndTenant(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	period := Period{From: "2026-12-01", To: "2026-12-02", Timezone: "Asia/Shanghai"}
	events := []Event{
		event("tenant_alpha", "a1", "chat", "m1", time.Date(2026, 12, 1, 9, 0, 0, 0, loc), 3, 1000, 200, 400, 30000),
		event("tenant_alpha", "a2", "chat", "m1", time.Date(2026, 12, 1, 10, 0, 0, 0, loc), 2, 500, 100, 100, 10000),
		event("tenant_alpha", "a3", "code", "m2", time.Date(2026, 12, 2, 9, 0, 0, 0, loc), 1, 200, 50, 0, 0),
		event("tenant_beta", "b1", "chat", "m1", time.Date(2026, 12, 1, 9, 0, 0, 0, loc), 9, 9000, 900, 0, 90000),
		event("tenant_alpha", "a4", "chat", "m1", time.Date(2026, 12, 3, 9, 0, 0, 0, loc), 7, 7000, 700, 0, 70000),
	}
	rates := CaliberRates{CallMicros: 200, InputMicrosPerK: 1000, OutputMicrosPerK: 4000, CacheMicrosPerK: 500}
	result, err := aggregateEvents("tenant_alpha", events, period, Filters{Function: "all", Model: "all"}, rates)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(result.Rows))
	}
	first := result.Rows[0]
	if first.Date != "2026-12-01" || first.Function != "chat" || first.Model != "m1" {
		t.Fatalf("unexpected first row: %+v", first)
	}
	if first.Calls != 5 || first.InputTokens != 1500 || first.OutputTokens != 300 {
		t.Fatalf("unexpected token/call totals: %+v", first)
	}
	if first.CachedTokens != 500 || first.ToolCostMicros != 40000 {
		t.Fatalf("unexpected cache/tool totals: %+v", first)
	}
	if first.CallCostMicros != 1000 || first.TokenCostMicros != 2200 ||
		first.CacheCostMicros != 250 || first.TotalCostMicros != 43450 {
		t.Fatalf("unexpected fees: %+v", first)
	}
	if result.Summary.Calls != 6 || result.Summary.TotalTokens != 2050 {
		t.Fatalf("unexpected summary: %+v", result.Summary)
	}
	if result.Summary.TotalCostMicros != 44050 {
		t.Fatalf("expected summary total 44050, got %d", result.Summary.TotalCostMicros)
	}
}

func TestAggregateEventsRespectsFilters(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	period := Period{From: "2026-12-01", To: "2026-12-02", Timezone: "Asia/Shanghai"}
	events := []Event{
		event("tenant_alpha", "a1", "chat", "m1", time.Date(2026, 12, 1, 9, 0, 0, 0, loc), 3, 1000, 200, 400, 0),
		event("tenant_alpha", "a2", "code", "m2", time.Date(2026, 12, 1, 10, 0, 0, 0, loc), 2, 500, 100, 100, 0),
	}
	result, err := aggregateEvents("tenant_alpha", events, period, Filters{Function: "code", Model: "m2"},
		CaliberRates{CallMicros: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 1 || result.Rows[0].Function != "code" || result.Rows[0].Calls != 2 {
		t.Fatalf("filter mismatch: %+v", result)
	}
}

func TestSelectCaliberUsesGenerationTime(t *testing.T) {
	nov := testCaliber("caliber-2026-11", time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	dec := testCaliber("caliber-2026-12", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	selected, err := selectCaliber([]CaliberVersion{dec, nov}, time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if selected.Version != nov.Version {
		t.Fatalf("expected Nov caliber, got %s", selected.Version)
	}
	snapshot := snapshotCaliber(selected, time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC))
	if snapshot.EffectiveFrom.Equal(dec.EffectiveFrom) || snapshot.BoundAt.IsZero() {
		t.Fatalf("caliber snapshot was not bound: %+v", snapshot)
	}
}
