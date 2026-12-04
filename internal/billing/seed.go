package billing

import "time"

// DefaultPriceRules seeds every mock tool version. summarize@1.1.0 has a
// future-dated change so the effective-period behavior is visible immediately.
func DefaultPriceRules() []PriceRule {
	prices := func(success, failure, timeout, rateLimited int64) map[CallResult]int64 {
		return map[CallResult]int64{
			ResultSuccess:     success,
			ResultFailure:     failure,
			ResultTimeout:     timeout,
			ResultRateLimited: rateLimited,
		}
	}
	return []PriceRule{
		{
			ToolKind: ToolKindBuiltin, ToolName: "summarize", ToolVersion: "1.0.0",
			Currency: DefaultCurrency, EffectiveFrom: seedTime("2026-01-01T00:00:00Z"),
			ResultPrices: prices(120, 0, 30, 0),
			Note:         "built-in summarize v1 baseline",
		},
		{
			ToolKind: ToolKindBuiltin, ToolName: "summarize", ToolVersion: "1.1.0",
			Currency: DefaultCurrency, EffectiveFrom: seedTime("2026-01-01T00:00:00Z"),
			ResultPrices: prices(120, 0, 30, 0),
			Note:         "summarize v1.1 baseline; closed by the June change",
		},
		{
			ToolKind: ToolKindBuiltin, ToolName: "summarize", ToolVersion: "1.1.0",
			Currency: DefaultCurrency, EffectiveFrom: seedTime("2026-06-01T00:00:00Z"),
			ResultPrices: prices(90, 0, 20, 0),
			Note:         "summarize v1.1 cheaper pricing; closed by the 2027 change",
		},
		{
			ToolKind: ToolKindBuiltin, ToolName: "summarize", ToolVersion: "1.1.0",
			Currency: DefaultCurrency, EffectiveFrom: seedTime("2027-01-01T00:00:00Z"),
			ResultPrices: prices(75, 0, 18, 0),
			Note:         "scheduled 2027 price change",
		},
		{
			ToolKind: ToolKindExternal, ToolName: "web_search", ToolVersion: "2.0.0",
			Currency: DefaultCurrency, EffectiveFrom: seedTime("2026-01-01T00:00:00Z"),
			ResultPrices: prices(500, 0, 100, 0),
			Note:         "external web search v2 baseline",
		},
		{
			ToolKind: ToolKindExternal, ToolName: "web_search", ToolVersion: "2.1.0",
			Currency: DefaultCurrency, EffectiveFrom: seedTime("2026-01-01T00:00:00Z"),
			ResultPrices: prices(500, 0, 100, 0),
			Note:         "external web search v2.1 baseline; closed by the October change",
		},
		{
			ToolKind: ToolKindExternal, ToolName: "web_search", ToolVersion: "2.1.0",
			Currency: DefaultCurrency, EffectiveFrom: seedTime("2026-10-01T00:00:00Z"),
			ResultPrices: prices(450, 0, 90, 0),
			Note:         "external web search v2.1",
		},
		{
			ToolKind: ToolKindExternal, ToolName: "translate", ToolVersion: "1.2.0",
			Currency: DefaultCurrency, EffectiveFrom: seedTime("2026-01-01T00:00:00Z"),
			ResultPrices: prices(200, 0, 40, 0),
			Note:         "external translate v1.2",
		},
		{
			ToolKind: ToolKindCompensation, ToolName: "retry_call", ToolVersion: "1.0.0",
			Currency: DefaultCurrency, EffectiveFrom: seedTime("2026-01-01T00:00:00Z"),
			ResultPrices: prices(50, 0, 10, 0),
			Note:         "retry compensation action",
		},
	}
}

func seedTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return parsed
}
