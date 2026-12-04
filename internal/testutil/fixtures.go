package testutil

import (
	"time"

	"costattribution/internal/budget"
	"costattribution/internal/domain"
	"costattribution/internal/pricing"
	"costattribution/internal/report"
	"costattribution/internal/rules"
)

func At(value string) time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return t
}

func PriceCatalog() domain.PriceCatalog {
	return domain.PriceCatalog{
		SchemaVersion: 1,
		Versions: []domain.PriceVersion{
			{
				ID:            "pv-01",
				EffectiveFrom: At("2026-01-01T00:00:00Z"),
				EffectiveTo:   ptrTime(At("2026-02-01T00:00:00Z")),
				Models: map[string]domain.ModelPrice{
					"alpha-1": {Currency: "USD", InputPer1K: 3, OutputPer1K: 12, CacheReadPer1K: 1, CacheWritePer1K: 4},
					"beta-2":  {Currency: "USD", InputPer1K: 2, OutputPer1K: 8, CacheReadPer1K: 0.5, CacheWritePer1K: 3},
				},
				Tools: map[string]domain.ToolPrice{
					"web_search": {Currency: "USD", PerCall: 0.02},
				},
			},
			{
				ID:            "pv-02",
				EffectiveFrom: At("2026-02-01T00:00:00Z"),
				Models: map[string]domain.ModelPrice{
					"alpha-1": {Currency: "USD", InputPer1K: 4, OutputPer1K: 16, CacheReadPer1K: 1.5, CacheWritePer1K: 5},
					"beta-2":  {Currency: "USD", InputPer1K: 2.5, OutputPer1K: 9, CacheReadPer1K: 0.6, CacheWritePer1K: 3.5},
				},
				Tools: map[string]domain.ToolPrice{
					"web_search": {Currency: "USD", PerCall: 0.03},
				},
			},
		},
	}
}

func Budgets() []domain.Budget {
	return []domain.Budget{
		{
			ID: "team-growth-jan", Scope: domain.ScopeTeam, Key: "growth",
			EffectiveFrom: At("2026-01-01T00:00:00Z"), EffectiveTo: ptrTime(At("2026-02-01T00:00:00Z")),
			Amount: 10, Currency: "USD",
			Approval: domain.Approval{Status: "approved", Approver: "finance", ApprovedAt: ptrTime(At("2025-12-15T00:00:00Z"))},
		},
		{
			ID: "team-growth-feb", Scope: domain.ScopeTeam, Key: "growth",
			EffectiveFrom: At("2026-02-01T00:00:00Z"), EffectiveTo: ptrTime(At("2026-03-01T00:00:00Z")),
			Amount: 12, Currency: "USD",
			Approval: domain.Approval{Status: "approved", Approver: "finance", ApprovedAt: ptrTime(At("2026-01-28T00:00:00Z"))},
		},
	}
}

func Rules() []domain.Rule {
	return []domain.Rule{
		{
			ID: "active-legacy-rule", Revision: 1,
			Match:         domain.RuleMatch{Customer: "initech", Feature: "chat"},
			Assign:        domain.Attribution{Team: "legacy-support"},
			EffectiveFrom: At("2026-01-01T00:00:00Z"),
			Approval:      domain.Approval{Status: "approved", Approver: "governance", ApprovedAt: ptrTime(At("2026-01-02T00:00:00Z"))},
			Reason:        "approved manual attribution", CreatedAt: At("2026-01-01T00:00:00Z"), UpdatedAt: At("2026-01-02T00:00:00Z"),
		},
		{
			ID: "pending-rule", Revision: 1,
			Match:         domain.RuleMatch{Customer: "acme"},
			Assign:        domain.Attribution{Team: "platform"},
			EffectiveFrom: At("2026-01-01T00:00:00Z"),
			Approval:      domain.Approval{Status: "pending"},
			Reason:        "awaiting approval", CreatedAt: At("2026-01-01T00:00:00Z"), UpdatedAt: At("2026-01-01T00:00:00Z"),
		},
		{
			ID: "expired-rule", Revision: 1,
			Match:         domain.RuleMatch{Customer: "globex"},
			Assign:        domain.Attribution{Customer: "globex-legacy"},
			EffectiveFrom: At("2026-01-01T00:00:00Z"), EffectiveTo: ptrTime(At("2026-02-01T00:00:00Z")),
			Approval: domain.Approval{Status: "approved", Approver: "finance", ApprovedAt: ptrTime(At("2025-12-20T00:00:00Z"))},
			Reason:   "expired mapping", CreatedAt: At("2025-12-20T00:00:00Z"), UpdatedAt: At("2025-12-20T00:00:00Z"),
		},
	}
}

func Adjustments() []domain.Adjustment {
	return []domain.Adjustment{
		{
			ID: "adj-growth", SourcePeriod: "2026-01", TargetPeriod: "2026-02",
			Scope: domain.ScopeTeam, Key: "growth", Amount: 2, Currency: "USD",
			Reason: "duplicate invoice", Explanation: "move duplicate invoice from January to February",
			EffectiveFrom: At("2026-02-01T00:00:00Z"),
			Approval:      domain.Approval{Status: "approved", Approver: "finance", ApprovedAt: ptrTime(At("2026-02-01T08:00:00Z"))},
			CreatedAt:     At("2026-01-31T00:00:00Z"),
		},
		{
			ID: "adj-pending", SourcePeriod: "2026-01", TargetPeriod: "2026-02",
			Scope: domain.ScopeCustomer, Key: "acme", Amount: 5, Currency: "USD",
			Reason: "pending", Explanation: "must not be applied",
			EffectiveFrom: At("2026-02-10T00:00:00Z"),
			Approval:      domain.Approval{Status: "pending"},
			CreatedAt:     At("2026-02-01T00:00:00Z"),
		},
	}
}

func Events() []domain.Event {
	return []domain.Event{
		Model("e-jan-1", "2026-01-05T10:00:00Z", "search", "growth", "acme", "alpha-1", 1000, 500, 100, 0, ""),
		Model("e-jan-2", "2026-01-10T10:00:00Z", "search", "growth", "acme", "alpha-1", 1000, 500, 0, 0, "e-jan-1"),
		Tool("e-jan-3", "2026-01-12T10:00:00Z", "report", "platform", "initech", "web_search", 2),
		Model("e-jan-4", "2026-01-15T10:00:00Z", "chat", "support", "initech", "alpha-1", 500, 200, 0, 0, ""),
		Model("e-jan-5", "2026-01-20T10:00:00Z", "search", "growth", "globex", "gamma-3", 1000, 100, 0, 0, ""),
		Model("e-feb-1", "2026-02-05T10:00:00Z", "report", "platform", "initech", "beta-2", 2000, 1000, 500, 0, ""),
		Tool("e-feb-2", "2026-02-07T10:00:00Z", "search", "growth", "acme", "browser_fetch", 2),
		Model("e-feb-3", "2026-02-10T10:00:00Z", "search", "growth", "acme", "alpha-1", 2000, 1000, 0, 0, ""),
	}
}

func Inputs(asOf time.Time) report.Inputs {
	catalog, err := pricing.New(PriceCatalog())
	if err != nil {
		panic(err)
	}
	budgets, err := budget.New(Budgets())
	if err != nil {
		panic(err)
	}
	ruleResolver, err := rules.New(Rules())
	if err != nil {
		panic(err)
	}
	return report.Inputs{
		Events:      Events(),
		Prices:      catalog,
		Budgets:     budgets,
		Rules:       ruleResolver,
		Adjustments: Adjustments(),
		AsOf:        asOf,
	}
}

func Model(id, ts, feature, team, customer, model string, in, out, cacheRead, cacheWrite int64, retryOf string) domain.Event {
	return domain.Event{
		ID: id, Kind: domain.KindModelCall, Timestamp: At(ts),
		Feature: feature, Team: team, Customer: customer, Model: model, RetryOf: retryOf,
		Usage: &domain.Usage{InputTokens: in, OutputTokens: out, CacheReadTokens: cacheRead, CacheWriteTokens: cacheWrite},
	}
}

func Tool(id, ts, feature, team, customer, tool string, calls int64) domain.Event {
	count := calls
	return domain.Event{
		ID: id, Kind: domain.KindToolCall, Timestamp: At(ts),
		Feature: feature, Team: team, Customer: customer, Tool: tool, ToolCalls: &count,
	}
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
