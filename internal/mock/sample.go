package mock

import (
	"hash/fnv"
	"math/rand/v2"

	"github.com/lsafjasf/unit-econ/internal/domain"
)

// SampleEvents is the deterministic local mock ledger of billable AI calls.
// Some events intentionally have no cost record yet so the missing-cost
// path can be exercised end to end.
func SampleEvents() []domain.UsageEvent {
	return []domain.UsageEvent{
		{EventID: "evt-001", TenantID: "tenant-a", FunctionID: "search", ModelID: "gpt-4o",
			CacheState: domain.CacheHit, Period: "2026-12-04", InputTokens: 1200, OutputTokens: 400,
			RevenueCents: 320, ToolCalls: 3},
		{EventID: "evt-002", TenantID: "tenant-a", FunctionID: "search", ModelID: "gpt-4o-mini",
			CacheState: domain.CacheMiss, Period: "2026-12-04", InputTokens: 800, OutputTokens: 200,
			RevenueCents: 90, ToolCalls: 1},
		{EventID: "evt-003", TenantID: "tenant-a", FunctionID: "database", ModelID: "claude-3.5",
			CacheState: domain.CacheBypass, Period: "2026-12-04", InputTokens: 2000, OutputTokens: 900,
			RevenueCents: 780, ToolCalls: 2},
		{EventID: "evt-004", TenantID: "tenant-b", FunctionID: "weather", ModelID: "gpt-4o-mini",
			CacheState: domain.CacheHit, Period: "2026-12-04", InputTokens: 300, OutputTokens: 80,
			RevenueCents: 25, ToolCalls: 1},
		{EventID: "evt-005", TenantID: "tenant-b", FunctionID: "search", ModelID: "gpt-4o",
			CacheState: domain.CacheMiss, Period: "2026-12-04", InputTokens: 1500, OutputTokens: 600,
			RevenueCents: 410, ToolCalls: 2},
		{EventID: "evt-006", TenantID: "tenant-b", FunctionID: "database", ModelID: "gpt-4o",
			CacheState: domain.CacheBypass, Period: "2026-12-04", InputTokens: 600, OutputTokens: 150,
			RevenueCents: 150, ToolCalls: 0},
		{EventID: "evt-007", TenantID: "tenant-a", FunctionID: "weather", ModelID: "claude-3.5",
			CacheState: domain.CacheHit, Period: "2026-12-04", InputTokens: 950, OutputTokens: 320,
			RevenueCents: 260, ToolCalls: 4},
		{EventID: "evt-008", TenantID: "tenant-b", FunctionID: "search", ModelID: "gpt-4o-mini",
			CacheState: domain.CacheMiss, Period: "2026-12-04", InputTokens: 450, OutputTokens: 120,
			RevenueCents: 45, ToolCalls: 0},
	}
}

// SampleMissingEventIDs marks the events whose vendor cost has not arrived.
func SampleMissingEventIDs() map[string]bool {
	return map[string]bool{"evt-003": true, "evt-007": true}
}

func seededRng(seedText string) *rand.Rand {
	h := fnv.New64a()
	h.Write([]byte(seedText))
	seed := h.Sum64()
	return rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}

// jitter applies a deterministic +/-15% adjustment while keeping the result
// strictly positive, so a missing cost is never fabricated as zero.
func jitter(rng *rand.Rand, base int64) int64 {
	if base <= 0 {
		return 0
	}
	delta := rng.Int64N(31) - 15 // -15 .. +15 percent
	adjusted := base * (100 + delta) / 100
	if adjusted < 1 {
		return 1
	}
	return adjusted
}

// EstimateCost builds a marked, reproducible cost estimate for an event whose
// real cost record is missing. Legitimately zero lines stay zero and carry
// real vouchers; every other line is strictly positive.
func EstimateCost(event domain.UsageEvent) domain.CostRecord {
	rng := seededRng(event.EventID)
	token := jitter(rng, TokenCostCents(event.ModelID, event.InputTokens, event.OutputTokens))
	tool := jitter(rng, ToolCostCents(event.FunctionID, event.ToolCalls))
	cache := jitter(rng, CacheCostCents(event.ModelID, event.CacheState, event.InputTokens))

	return domain.CostRecord{
		EventID:    event.EventID,
		Period:     event.Period,
		TokenCents: &token,
		ToolCents:  &tool,
		CacheCents: &cache,
		Estimated:  true,
		Source:     "local-mock-estimate",
	}
}

// VoucherForZero returns real-looking evidence for a genuinely zero cost line.
func VoucherForZero(event domain.UsageEvent, kind string) domain.Voucher {
	return domain.Voucher{
		ID:         "vch-" + event.EventID + "-" + kind,
		EventID:    event.EventID,
		Kind:       kind,
		IssuedBy:   "local-mock-billing",
		IssuedAt:   event.Period + "T00:00:00Z",
		DocumentNo: "MOCK-" + event.EventID + "-" + kind,
		Evidence:   "free-tier-allowance-or-not-invoked",
	}
}
