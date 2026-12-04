// Package pricing validates versioned price books and turns forecast token /
// tool volumes into the three disjoint cost categories: token cost, cache
// cost and tool-call cost. All arithmetic is plain Go standard library math.
package pricing

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"usageforecast/internal/domain"
)

// ErrInvalidPriceBook is returned when a manual price adjustment fails
// validation.
var ErrInvalidPriceBook = errors.New("pricing: invalid price book")

const tokensPerMillion = 1_000_000.0

// Validate checks a manual price document before it is versioned and used.
func Validate(book domain.PriceBook) error {
	if strings.TrimSpace(book.Version) == "" {
		return fmt.Errorf("%w: version is required", ErrInvalidPriceBook)
	}
	if len(book.Models) == 0 {
		return fmt.Errorf("%w: at least one model price is required", ErrInvalidPriceBook)
	}
	seen := map[string]bool{}
	for _, m := range book.Models {
		if strings.TrimSpace(m.ModelID) == "" {
			return fmt.Errorf("%w: model id empty", ErrInvalidPriceBook)
		}
		if seen[m.ModelID] {
			return fmt.Errorf("%w: duplicate model %q", ErrInvalidPriceBook, m.ModelID)
		}
		seen[m.ModelID] = true
		if m.InputPer1M < 0 || m.OutputPer1M < 0 || m.CacheWritePer1M < 0 || m.CacheReadPer1M < 0 {
			return fmt.Errorf("%w: negative token price for %s", ErrInvalidPriceBook, m.ModelID)
		}
		if m.InputPer1M == 0 && m.OutputPer1M == 0 {
			return fmt.Errorf("%w: %s has zero input and output price", ErrInvalidPriceBook, m.ModelID)
		}
		toolKinds := map[string]bool{}
		for _, tp := range m.ToolPrices {
			if strings.TrimSpace(tp.Kind) == "" {
				return fmt.Errorf("%w: empty tool kind for %s", ErrInvalidPriceBook, m.ModelID)
			}
			if toolKinds[tp.Kind] {
				return fmt.Errorf("%w: duplicate tool kind %q for %s", ErrInvalidPriceBook, tp.Kind, m.ModelID)
			}
			toolKinds[tp.Kind] = true
			if tp.PerCall < 0 {
				return fmt.Errorf("%w: negative tool price for %s/%s", ErrInvalidPriceBook, m.ModelID, tp.Kind)
			}
		}
	}
	return nil
}

// QuantitySet is the forecast interval for every billed volume of one slice.
// Tool ranges are keyed by tool kind.
type QuantitySet struct {
	UncachedInput domain.Range
	CacheWrite    domain.Range
	CacheRead     domain.Range
	Output        domain.Range
	ToolByKind    map[string]domain.Range
}

func money(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// rangeFromLinear multiplies a volume Range by a unit price (per token when
// price is per 1M tokens, or per call for tools).
func rangeFromTokens(r domain.Range, per1M float64) domain.Range {
	k := per1M / tokensPerMillion
	return domain.Range{Low: money(r.Low * k), Base: money(r.Base * k), High: money(r.High * k)}
}

func rangeFromCalls(r domain.Range, perCall float64) domain.Range {
	return domain.Range{Low: money(r.Low * perCall), Base: money(r.Base * perCall), High: money(r.High * perCall)}
}

func addRanges(rs ...domain.Range) domain.Range {
	var out domain.Range
	for _, r := range rs {
		out.Low += r.Low
		out.Base += r.Base
		out.High += r.High
	}
	return domain.Range{Low: money(out.Low), Base: money(out.Base), High: money(out.High)}
}

// SliceCost computes the disjoint cost breakdown for one slice using the
// matching model price card. It returns an error when the model or a tool
// kind used by the forecast has no manual price.
func SliceCost(book domain.PriceBook, modelID string, q QuantitySet) (domain.CostBreakdown, error) {
	mp, ok := book.ModelPrice(modelID)
	if !ok {
		return domain.CostBreakdown{}, fmt.Errorf("pricing: no price for model %q (price version %s)", modelID, book.Version)
	}
	inputCost := rangeFromTokens(q.UncachedInput, mp.InputPer1M)
	outputCost := rangeFromTokens(q.Output, mp.OutputPer1M)
	cacheWriteCost := rangeFromTokens(q.CacheWrite, mp.CacheWritePer1M)
	cacheReadCost := rangeFromTokens(q.CacheRead, mp.CacheReadPer1M)

	var toolParts []domain.Range
	knownKinds := make(map[string]bool, len(mp.ToolPrices))
	for _, tp := range mp.ToolPrices {
		knownKinds[tp.Kind] = true
	}
	// Deterministic order for stable arithmetic/debugging.
	kinds := make([]string, 0, len(q.ToolByKind))
	for k := range q.ToolByKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		price, ok := mp.ToolPriceFor(kind)
		if !ok {
			return domain.CostBreakdown{}, fmt.Errorf("pricing: model %q has no price for tool kind %q", modelID, kind)
		}
		toolParts = append(toolParts, rangeFromCalls(q.ToolByKind[kind], price))
	}
	toolCost := addRanges(toolParts...)
	tokenCost := addRanges(inputCost, outputCost)
	cacheCost := addRanges(cacheWriteCost, cacheReadCost)
	total := addRanges(tokenCost, cacheCost, toolCost)
	return domain.CostBreakdown{
		InputCost:      inputCost,
		OutputCost:     outputCost,
		CacheWriteCost: cacheWriteCost,
		CacheReadCost:  cacheReadCost,
		ToolCost:       toolCost,
		TokenCost:      tokenCost,
		CacheCost:      cacheCost,
		TotalCost:      total,
	}, nil
}

// RecomputeSliceCost re-derives a stored slice cost from its forecast ranges
// and the price book; used by the verify command and tests.
func RecomputeSliceCost(book domain.PriceBook, s domain.SliceForecast) (domain.CostBreakdown, error) {
	return SliceCost(book, s.Key.ModelID, QuantitySet{
		UncachedInput: s.UncachedInputTokens,
		CacheWrite:    s.CacheWriteTokens,
		CacheRead:     s.CacheReadTokens,
		Output:        s.OutputTokens,
		ToolByKind:    s.ToolCallsByKind,
	})
}

// SumCosts aggregates slice cost breakdowns into a total breakdown.
func SumCosts(slices []domain.SliceForecast) domain.CostBreakdown {
	var out domain.CostBreakdown
	for _, s := range slices {
		c := s.Cost
		out.InputCost = addRanges(out.InputCost, c.InputCost)
		out.OutputCost = addRanges(out.OutputCost, c.OutputCost)
		out.CacheWriteCost = addRanges(out.CacheWriteCost, c.CacheWriteCost)
		out.CacheReadCost = addRanges(out.CacheReadCost, c.CacheReadCost)
		out.ToolCost = addRanges(out.ToolCost, c.ToolCost)
		out.TokenCost = addRanges(out.TokenCost, c.TokenCost)
		out.CacheCost = addRanges(out.CacheCost, c.CacheCost)
		out.TotalCost = addRanges(out.TotalCost, c.TotalCost)
	}
	return out
}

// ApproxEq reports whether two money values are within tolerance.
func ApproxEq(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}
