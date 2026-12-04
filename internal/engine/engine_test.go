package engine

import (
	"errors"
	"testing"

	"github.com/lsafjasf/unit-econ/internal/domain"
)

func i64(v int64) *int64 { return &v }

func sampleEvents() []domain.UsageEvent {
	return []domain.UsageEvent{
		{EventID: "e1", TenantID: "t1", FunctionID: "search", ModelID: "gpt-4o",
			CacheState: domain.CacheHit, Period: "2026-12-04", InputTokens: 100, OutputTokens: 50,
			RevenueCents: 200, ToolCalls: 2},
		{EventID: "e2", TenantID: "t1", FunctionID: "search", ModelID: "gpt-4o",
			CacheState: domain.CacheHit, Period: "2026-12-04", InputTokens: 100, OutputTokens: 50,
			RevenueCents: 100, ToolCalls: 1},
	}
}

func TestAggregateComputesProfitAndGroups(t *testing.T) {
	events := sampleEvents()
	costs := map[string]domain.CostRecord{
		"e1": {EventID: "e1", TokenCents: i64(40), ToolCents: i64(10), CacheCents: i64(5)},
		"e2": {EventID: "e2", TokenCents: i64(30), ToolCents: i64(5), CacheCents: i64(0),
			VoucherIDs: []string{"v1"}},
	}
	vouchers := map[string]domain.Voucher{"v1": {ID: "v1", EventID: "e2"}}

	result, err := Aggregate(events, costs, vouchers)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("expected 1 group, got %d", len(result.Rows))
	}
	row := result.Rows[0]
	if row.RevenueCents != 300 || row.TokenCostCents != 70 || row.ToolCostCents != 15 ||
		row.CacheCostCents != 5 || row.GrossProfitCents != 210 {
		t.Fatalf("unexpected totals: %+v", row)
	}
	if row.GrossProfitCents != row.RevenueCents-row.TokenCostCents-row.ToolCostCents-row.CacheCostCents {
		t.Fatal("gross profit identity broken")
	}
	if len(row.EventIDs) != 2 || row.Events != 2 {
		t.Fatal("event traceability ids missing")
	}
}

func TestAggregateRejectsMissingCost(t *testing.T) {
	events := sampleEvents()
	costs := map[string]domain.CostRecord{
		"e1": {EventID: "e1", TokenCents: i64(40), ToolCents: i64(10), CacheCents: i64(5)},
	}
	var missing ErrMissingCost
	_, err := Aggregate(events, costs, map[string]domain.Voucher{})
	if !errors.As(err, &missing) {
		t.Fatalf("expected ErrMissingCost, got %v", err)
	}
	if len(missing.EventIDs) != 1 || missing.EventIDs[0] != "e2" {
		t.Fatalf("missing ids wrong: %v", missing.EventIDs)
	}
}

func TestAggregateRejectsZeroWithoutVoucher(t *testing.T) {
	events := sampleEvents()
	costs := map[string]domain.CostRecord{
		"e1": {EventID: "e1", TokenCents: i64(0), ToolCents: i64(10), CacheCents: i64(5)},
		"e2": {EventID: "e2", TokenCents: i64(30), ToolCents: i64(5), CacheCents: i64(2)},
	}
	if _, err := Aggregate(events, costs, map[string]domain.Voucher{}); err == nil {
		t.Fatal("expected voucher validation error")
	}
}
