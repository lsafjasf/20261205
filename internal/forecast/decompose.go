// Package forecast implements seasonal decomposition and robust anomaly
// detection using only the Go standard library. Seasonal variation and
// anomalous traffic are modeled separately.
package forecast

import (
	"math"
	"sort"

	"capacityplanner/internal/domain"
)

const madToSigma = 1.4826     // MAD -> 正态分布标准差的换算系数
const anomalyZThreshold = 3.0 // 稳健 z 分数超过该值判为异常

type fit struct {
	slope       float64
	intercept   float64
	period      int
	seasonality map[int]float64
}

// linearTrend performs ordinary least squares on (index, value).
func linearTrend(values []float64) (slope, intercept float64) {
	n := float64(len(values))
	var sumX, sumY, sumXY, sumXX float64
	for i, v := range values {
		x := float64(i)
		sumX += x
		sumY += v
		sumXY += x * v
		sumXX += x * x
	}
	denom := n*sumXX - sumX*sumX
	if denom == 0 {
		return 0, sumY / n
	}
	slope = (n*sumXY - sumX*sumY) / denom
	intercept = (sumY - slope*sumX) / n
	return slope, intercept
}

// seasonalIndices computes average detrended ratio per phase, normalized so
// the mean seasonal multiplier across one period is 1.0.
func seasonalIndices(values []float64, slope, intercept float64, period int) map[int]float64 {
	sums := make(map[int]float64, period)
	counts := make(map[int]int, period)
	for i, v := range values {
		trend := intercept + slope*float64(i)
		if trend <= 0 {
			trend = 1e-9
		}
		phase := i % period
		sums[phase] += v / trend
		counts[phase]++
	}
	indices := make(map[int]float64, period)
	var mean float64
	for phase := 0; phase < period; phase++ {
		if counts[phase] == 0 {
			indices[phase] = 1
		} else {
			indices[phase] = sums[phase] / float64(counts[phase])
		}
		mean += indices[phase]
	}
	mean /= float64(period)
	for phase := range indices {
		indices[phase] /= mean
	}
	return indices
}

// median returns the median of a copy of values.
func median(values []float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// robustScale returns the MAD-based sigma of residuals.
func robustScale(residuals []float64) (center, sigma float64) {
	center = median(residuals)
	dev := make([]float64, len(residuals))
	for i, r := range residuals {
		dev[i] = math.Abs(r - center)
	}
	return center, median(dev) * madToSigma
}

// Decompose fits trend and seasonality, then flags anomalies using a robust
// z-score. Anomalous buckets are reported separately (with sample indices) and
// excluded from the final residual scale so spikes cannot inflate the normal
// baseline.
func Decompose(values []float64, period int, metric domain.Metric) (fit, []domain.Anomaly, []int, float64) {
	if period <= 1 {
		period = len(values)
	}
	slope, intercept := linearTrend(values)
	seasonality := seasonalIndices(values, slope, intercept, period)

	type res struct {
		idx int
		r   float64
	}
	all := make([]res, len(values))
	raw := make([]float64, len(values))
	for i, v := range values {
		trend := intercept + slope*float64(i)
		baseline := trend * seasonality[i%period]
		raw[i] = v - baseline
		all[i] = res{i, raw[i]}
	}

	center, sigma := robustScale(raw)
	if sigma == 0 {
		sigma = 1e-9
	}

	var anomalies []domain.Anomaly
	var anomalyIdx []int
	cleanResiduals := make([]float64, 0, len(values))
	for _, item := range all {
		z := (item.r - center) / sigma
		if z > anomalyZThreshold {
			i := item.idx
			baseline := (intercept + slope*float64(i)) * seasonality[i%period]
			anomalies = append(anomalies, domain.Anomaly{
				Metric:   metric,
				Value:    values[i],
				Baseline: baseline,
				ZScore:   z,
			})
			anomalyIdx = append(anomalyIdx, i)
		} else {
			cleanResiduals = append(cleanResiduals, item.r)
		}
	}

	_, cleanSigma := robustScale(cleanResiduals)
	if cleanSigma == 0 {
		cleanSigma = sigma
	}

	return fit{
		slope:       slope,
		intercept:   intercept,
		period:      period,
		seasonality: seasonality,
	}, anomalies, anomalyIdx, cleanSigma
}
