package domain

// Cache states are the fourth aggregation dimension.
const (
	CacheHit    = "hit"
	CacheMiss   = "miss"
	CacheBypass = "bypass"
)

// ValidCacheState reports whether s is one of the supported cache states.
func ValidCacheState(s string) bool {
	return s == CacheHit || s == CacheMiss || s == CacheBypass
}

// UsageEvent is one billable AI invocation recorded by the product.
// All monetary fields are expressed in integer cents to avoid float drift.
type UsageEvent struct {
	EventID      string `json:"event_id"`
	TenantID     string `json:"tenant_id"`
	FunctionID   string `json:"function_id"`
	ModelID      string `json:"model_id"`
	CacheState   string `json:"cache_state"`
	Period       string `json:"period"` // e.g. 2026-12-04
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
	RevenueCents int64  `json:"revenue_cents"`
	ToolCalls    int    `json:"tool_calls"`
}

// CostRecord is the real cost ledger entry for a usage event.
// A nil pointer means the amount was absent when the record was ingested;
// absent amounts must never be silently treated as zero.
type CostRecord struct {
	EventID      string   `json:"event_id"`
	Period       string   `json:"period"`
	TokenCents   *int64   `json:"token_cents"`
	ToolCents    *int64   `json:"tool_cents"`
	CacheCents   *int64   `json:"cache_cents"`
	VoucherIDs   []string `json:"voucher_ids,omitempty"`
	Estimated    bool     `json:"estimated"`
	Source       string   `json:"source"`
	ReceivedAt   string   `json:"received_at"`
	ReportingKey string   `json:"reporting_key"`
}

// MissingCost is an event whose cost ledger entry has not arrived (or is
// incomplete). These rows are surfaced explicitly instead of being zeroed.
type MissingCost struct {
	EventID string `json:"event_id"`
	Period  string `json:"period"`
	Reason  string `json:"reason"`
}

// Voucher is real evidence that a zero-cost line item is genuine. A zero
// amount without a registered voucher is rejected at ingestion.
type Voucher struct {
	ID         string `json:"id"`
	EventID    string `json:"event_id"`
	Kind       string `json:"kind"`
	IssuedBy   string `json:"issued_by"`
	IssuedAt   string `json:"issued_at"`
	DocumentNo string `json:"document_no"`
	Evidence   string `json:"evidence"`
}

// GroupKey identifies one unit-economics aggregation cell.
type GroupKey struct {
	TenantID   string `json:"tenant_id"`
	FunctionID string `json:"function_id"`
	ModelID    string `json:"model_id"`
	CacheState string `json:"cache_state"`
}

// GroupRow is one verifiable aggregation result.
type GroupRow struct {
	GroupKey
	Period           string   `json:"period"`
	Events           int      `json:"events"`
	InputTokens      int64    `json:"input_tokens"`
	OutputTokens     int64    `json:"output_tokens"`
	ToolCalls        int      `json:"tool_calls"`
	RevenueCents     int64    `json:"revenue_cents"`
	TokenCostCents   int64    `json:"token_cost_cents"`
	ToolCostCents    int64    `json:"tool_cost_cents"`
	CacheCostCents   int64    `json:"cache_cost_cents"`
	GrossProfitCents int64    `json:"gross_profit_cents"`
	EstimatedEvents  int      `json:"estimated_events"`
	EventIDs         []string `json:"event_ids"`
}

// MarginPercentBp is gross margin in basis points (0..10000), guarded for
// zero revenue. -1 means margin is undefined.
func (r GroupRow) MarginPercentBp() int64 {
	if r.RevenueCents <= 0 {
		return -1
	}
	return r.GrossProfitCents * 10000 / r.RevenueCents
}
