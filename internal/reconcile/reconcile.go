// Package reconcile implements actual-data backfill with a strict
// deviation-only update: each imported actuals document is compared against a
// published forecast, only the per-slice/per-metric deltas are appended to
// the deviation log, and multiplicative correction factors are derived from
// those deltas. The published forecast document is never modified.
package reconcile

import (
	"fmt"
	"math"
	"sort"
	"time"

	"usageforecast/internal/domain"
)

// Correction clamp bounds prevent a single bad export from injecting an
// extreme multiplier into the next forecast.
const (
	minCorrectionFactor = 0.25
	maxCorrectionFactor = 4.0
)

// Apply compares actuals with a published forecast and returns the append-only
// batch of deviation records plus the updated correction set (previous
// corrections for slices absent from this batch are preserved).
func Apply(
	forecast *domain.Result,
	actuals domain.ActualsDoc,
	batchID string,
	existing []domain.Correction,
	sourceFile string,
	now time.Time,
) (domain.BackfillBatch, []domain.Correction, error) {
	if forecast == nil {
		return domain.BackfillBatch{}, nil, fmt.Errorf("reconcile: nil forecast")
	}
	sfByKey := make(map[string]domain.SliceForecast, len(forecast.Slices))
	for _, sf := range forecast.Slices {
		sfByKey[sf.Key.Key()] = sf
	}

	batch := domain.BackfillBatch{
		BatchID:     batchID,
		ImportedAt:  now.UTC().Format(time.RFC3339),
		CycleID:     actuals.CycleID,
		SourceFile:  sourceFile,
		ForecastRef: forecast.RunID,
	}

	newCorrections := map[string]domain.Correction{}
	for _, c := range existing {
		newCorrections[c.Key] = c
	}

	for _, rec := range actuals.Records {
		sf, ok := sfByKey[rec.Key.Key()]
		if !ok {
			continue
		}
		actualTotalTools := 0.0
		for _, v := range rec.ToolCalls {
			actualTotalTools += v
		}

		type metricPair struct {
			name   string
			base   float64
			actual float64
		}
		pairs := []metricPair{
			{domain.MetricRequests, sf.Requests.Base, rec.Requests},
			{domain.MetricUncachedInputTokens, sf.UncachedInputTokens.Base, rec.UncachedInputTokens},
			{domain.MetricCacheWriteTokens, sf.CacheWriteTokens.Base, rec.CacheWriteTokens},
			{domain.MetricCacheReadTokens, sf.CacheReadTokens.Base, rec.CacheReadTokens},
			{domain.MetricOutputTokens, sf.OutputTokens.Base, rec.OutputTokens},
			{"tool_calls", sf.ToolCalls.Base, actualTotalTools},
		}
		for kind, r := range sf.ToolCallsByKind {
			pairs = append(pairs, metricPair{
				name:   domain.ToolMetricKindPrefix + kind,
				base:   r.Base,
				actual: rec.ToolCalls[kind],
			})
		}

		corrFactors := map[string]float64{}
		for _, p := range pairs {
			if p.base <= 1e-9 && p.actual <= 1e-9 {
				continue
			}
			delta := p.actual - p.base
			deltaPct := 0.0
			factor := 1.0
			if p.base > 1e-9 {
				deltaPct = delta / p.base
				factor = p.actual / p.base
			} else if p.actual > 1e-9 {
				factor = maxCorrectionFactor
			}
			factor = clamp(factor, minCorrectionFactor, maxCorrectionFactor)
			corrFactors[p.name] = round6(factor)

			batch.Records = append(batch.Records, domain.DeviationRecord{
				BatchID:          batchID,
				CycleID:          actuals.CycleID,
				SliceKey:         rec.Key,
				Metric:           p.name,
				ForecastBase:     round2(p.base),
				Actual:           round2(p.actual),
				Delta:            round2(delta),
				DeltaPct:         deltaPct,
				CorrectionFactor: factor,
			})
		}
		if len(corrFactors) > 0 {
			newCorrections[rec.Key.Key()] = domain.Correction{
				Key:       rec.Key.Key(),
				UpdatedAt: batch.ImportedAt,
				BatchID:   batchID,
				Factors:   corrFactors,
			}
		}
	}

	batch.RecordCount = len(batch.Records)
	if batch.RecordCount == 0 {
		return batch, nil, fmt.Errorf("reconcile: no matching slices between actuals and forecast")
	}

	corrections := make([]domain.Correction, 0, len(newCorrections))
	for _, c := range newCorrections {
		corrections = append(corrections, c)
	}
	sort.Slice(corrections, func(i, j int) bool { return corrections[i].Key < corrections[j].Key })
	return batch, corrections, nil
}

// Summary builds the reconciliation block embedded in a result.
func Summary(log domain.DeviationLog, corrections []domain.Correction, applied bool) *domain.ReconciliationSummary {
	sum := &domain.ReconciliationSummary{
		BackfillCount:   len(log.Batches),
		CorrectedSlices: len(corrections),
		AppliedToResult: applied && len(corrections) > 0,
	}
	for _, b := range log.Batches {
		sum.DeviationCount += len(b.Records)
		for _, r := range b.Records {
			if a := math.Abs(r.DeltaPct); a > sum.MaxAbsDeltaPct {
				sum.MaxAbsDeltaPct = a
			}
		}
	}
	if n := len(log.Batches); n > 0 {
		last := log.Batches[n-1]
		sum.LastBatchID = last.BatchID
		sum.LastCycleID = last.CycleID
		top := append([]domain.DeviationRecord(nil), last.Records...)
		sort.Slice(top, func(i, j int) bool {
			return math.Abs(top[i].DeltaPct) > math.Abs(top[j].DeltaPct)
		})
		if len(top) > 8 {
			top = top[:8]
		}
		sum.TopDeviations = top
	}
	return sum
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }
