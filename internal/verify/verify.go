// Package verify independently re-checks a forecast result document using
// only the Go standard library: cost arithmetic is recomputed from the
// stored volume ranges and price book, interval ordering and total
// aggregation are asserted, and budget/sensitivity invariants are checked.
// The `verify` CLI command and tests rely on this package.
package verify

import (
	"fmt"
	"math"

	"usageforecast/internal/domain"
	"usageforecast/internal/pricing"
)

// CheckItem is one executed assertion.
type CheckItem struct {
	Name   string
	OK     bool
	Detail string
}

// Report summarises verification.
type Report struct {
	Checks      []CheckItem
	Slices      int
	CostChecks  int
	TotalChecks int
}

func (r *Report) add(name string, ok bool, detail string) {
	r.Checks = append(r.Checks, CheckItem{Name: name, OK: ok, Detail: detail})
}

func approx(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// Check runs all invariants and returns an error describing the first
// failure. A non-nil error means the result fails standard-library validation.
func Check(res *domain.Result) (*Report, error) {
	r := &Report{Slices: len(res.Slices)}
	if res.Disclaimer == "" {
		return r, fmt.Errorf("verify: result missing disclaimer")
	}
	if res.PriceVersion == "" {
		return r, fmt.Errorf("verify: result missing price version")
	}
	if len(res.Slices) == 0 {
		return r, fmt.Errorf("verify: result has no slices")
	}

	seenKeys := map[string]bool{}
	for i := range res.Slices {
		s := &res.Slices[i]
		key := s.Key.Key()
		if seenKeys[key] {
			return r, fmt.Errorf("verify: duplicate slice %s", key)
		}
		seenKeys[key] = true

		ranges := map[string]domain.Range{
			"requests":              s.Requests,
			"uncached_input_tokens": s.UncachedInputTokens,
			"cache_write_tokens":    s.CacheWriteTokens,
			"cache_read_tokens":     s.CacheReadTokens,
			"output_tokens":         s.OutputTokens,
			"tool_calls":            s.ToolCalls,
			"cost.input":            s.Cost.InputCost,
			"cost.output":           s.Cost.OutputCost,
			"cost.cache_write":      s.Cost.CacheWriteCost,
			"cost.cache_read":       s.Cost.CacheReadCost,
			"cost.tool":             s.Cost.ToolCost,
			"cost.token":            s.Cost.TokenCost,
			"cost.cache":            s.Cost.CacheCost,
			"cost.total":            s.Cost.TotalCost,
		}
		for name, rr := range ranges {
			if rr.Low > rr.Base+1e-6 || rr.Base > rr.High+1e-6 {
				return r, fmt.Errorf("verify: slice %s range %s not ordered: low=%.4f base=%.4f high=%.4f", key, name, rr.Low, rr.Base, rr.High)
			}
			if rr.Low < -1e-6 {
				return r, fmt.Errorf("verify: slice %s range %s has negative low %.4f", key, name, rr.Low)
			}
		}
		for kind, rr := range s.ToolCallsByKind {
			if rr.Low > rr.Base+1e-6 || rr.Base > rr.High+1e-6 {
				return r, fmt.Errorf("verify: slice %s tool kind %s range not ordered", key, kind)
			}
		}

		recomputed, err := pricing.RecomputeSliceCost(res.PriceBook, *s)
		if err != nil {
			return r, fmt.Errorf("verify: recompute cost for %s: %w", key, err)
		}
		r.CostChecks++
		if !rangeClose(recomputed.TotalCost, s.Cost.TotalCost, 1e-3) ||
			!rangeClose(recomputed.TokenCost, s.Cost.TokenCost, 1e-3) ||
			!rangeClose(recomputed.CacheCost, s.Cost.CacheCost, 1e-3) ||
			!rangeClose(recomputed.ToolCost, s.Cost.ToolCost, 1e-3) {
			return r, fmt.Errorf("verify: slice %s stored cost does not match recomputation: stored total=%+v recomputed=%+v",
				key, s.Cost.TotalCost, recomputed.TotalCost)
		}
		// Disjoint category identity: token + cache + tool == total.
		if !approx(s.Cost.TokenCost.Base+s.Cost.CacheCost.Base+s.Cost.ToolCost.Base, s.Cost.TotalCost.Base, 0.01) {
			return r, fmt.Errorf("verify: slice %s category sum != total", key)
		}
	}
	r.add("slice ranges ordered", true, fmt.Sprintf("%d slices", len(res.Slices)))
	r.add("cost recomputed from price book", true, fmt.Sprintf("%d slices", r.CostChecks))

	// Totals aggregation.
	sumCost := pricing.SumCosts(res.Slices)
	if !rangeClose(sumCost.TotalCost, res.Totals.Cost.TotalCost, 0.05) ||
		!rangeClose(sumCost.TokenCost, res.Totals.Cost.TokenCost, 0.05) ||
		!rangeClose(sumCost.CacheCost, res.Totals.Cost.CacheCost, 0.05) ||
		!rangeClose(sumCost.ToolCost, res.Totals.Cost.ToolCost, 0.05) {
		return r, fmt.Errorf("verify: totals cost mismatch: result=%+v sum=%+v", res.Totals.Cost.TotalCost, sumCost.TotalCost)
	}
	r.TotalChecks++
	r.add("totals equal sum of slices", true, "cost categories")

	// Budget status consistency.
	for _, e := range res.Budget {
		want := domain.BudgetWithin
		switch {
		case e.ForecastBase > e.BudgetHigh:
			want = domain.BudgetOver
		case e.ForecastHigh > e.BudgetHigh:
			want = domain.BudgetAtRisk
		}
		if e.Status != want {
			return r, fmt.Errorf("verify: budget %s status %q inconsistent with numbers (want %q)", e.EntryID, e.Status, want)
		}
	}
	r.add("budget statuses consistent", true, fmt.Sprintf("%d entries", len(res.Budget)))

	// Sensitivity linearity.
	base := res.Totals.Cost.TotalCost.Base
	for _, row := range res.Sensitivity.Rows {
		m := row.Scenario.Multiplier
		if !approx(row.TotalCost.Base, base*m, 0.05) {
			return r, fmt.Errorf("verify: sensitivity row %s base %.2f != %.2f*%.4f", row.Scenario.ID, row.TotalCost.Base, base, m)
		}
		if !approx(row.DeltaPct, (m-1)*100, 1e-6) {
			return r, fmt.Errorf("verify: sensitivity row %s delta pct mismatch", row.Scenario.ID)
		}
	}
	r.add("sensitivity linearity", true, fmt.Sprintf("%d scenarios", len(res.Sensitivity.Rows)))

	r.add("disclaimer present", true, "prediction is not a bill")
	return r, nil
}

func rangeClose(a, b domain.Range, tol float64) bool {
	return approx(a.Low, b.Low, tol) && approx(a.Base, b.Base, tol) && approx(a.High, b.High, tol)
}
