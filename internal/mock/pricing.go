package mock

// Rates are expressed in micro-cents per token (1 cent = 1,000,000 micro-cents)
// so every price computation stays in integer arithmetic.
type ModelRate struct {
	InputMicroCents     int64
	OutputMicroCents    int64
	CacheReadMicroCents int64
}

// ModelRates is the local mock price book. In production this would be
// reconciled against vendor invoices; here it ships with the binary.
var ModelRates = map[string]ModelRate{
	"gpt-4o":      {InputMicroCents: 250, OutputMicroCents: 1000, CacheReadMicroCents: 125},
	"gpt-4o-mini": {InputMicroCents: 15, OutputMicroCents: 60, CacheReadMicroCents: 8},
	"claude-3.5":  {InputMicroCents: 300, OutputMicroCents: 1500, CacheReadMicroCents: 30},
}

// ToolCentsPerCall prices one tool invocation by function, in integer cents.
var ToolCentsPerCall = map[string]int64{
	"search":   2,
	"database": 5,
	"weather":  1,
}

const defaultToolCentsPerCall int64 = 3

// microToCents converts micro-cents to whole cents using ceiling rounding:
// any positive usage bills at least one cent. A genuinely zero amount only
// arises from zero usage (no tool call, no cache read), which still requires
// a registered voucher before ingestion.
func microToCents(micro int64) int64 {
	if micro <= 0 {
		return 0
	}
	return (micro + 999999) / 1000000
}

// TokenCostCents computes the deterministic list-price token cost for an
// event from the local price book.
func TokenCostCents(model string, inputTokens, outputTokens int64) int64 {
	rate, ok := ModelRates[model]
	if !ok {
		rate = ModelRates["gpt-4o-mini"]
	}
	micro := inputTokens*rate.InputMicroCents + outputTokens*rate.OutputMicroCents
	return microToCents(micro)
}

// CacheCostCents returns the cache read fee; only cache hits incur one.
func CacheCostCents(model, cacheState string, inputTokens int64) int64 {
	if cacheState != "hit" || inputTokens == 0 {
		return 0
	}
	rate, ok := ModelRates[model]
	if !ok {
		rate = ModelRates["gpt-4o-mini"]
	}
	return microToCents(inputTokens * rate.CacheReadMicroCents)
}

// ToolCostCents prices all tool calls of one event.
func ToolCostCents(function string, calls int) int64 {
	perCall, ok := ToolCentsPerCall[function]
	if !ok {
		perCall = defaultToolCentsPerCall
	}
	return perCall * int64(calls)
}
