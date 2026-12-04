package forecast

import (
	"math"
	"time"

	"usageforecast/internal/domain"
)

// z80 is the normal quantile for an ~80% central interval (P10/P90).
const z80 = 1.2816

// minBand and maxBand clamp the relative interval half-width so intervals stay
// readable even for very smooth or very noisy series.
const (
	minBand = 0.06
	maxBand = 0.45
)

// weekdayFactors estimates the 7-day seasonal multipliers from history. Each
// factor is centred so the mean of the seven factors is 1.
func weekdayFactors(dates []time.Time, values []float64) [7]float64 {
	var sums [7]float64
	var counts [7]int
	var total float64
	for i, d := range dates {
		wd := int(d.Weekday())
		sums[wd] += values[i]
		counts[wd]++
		total += values[i]
	}
	grandMean := total / float64(len(values))
	var factors [7]float64
	var factorSum float64
	for w := 0; w < 7; w++ {
		if counts[w] > 0 && grandMean > 0 {
			factors[w] = (sums[w] / float64(counts[w])) / grandMean
		} else {
			factors[w] = 1
		}
		factorSum += factors[w]
	}
	meanFactor := factorSum / 7
	if meanFactor > 0 {
		for w := range factors {
			factors[w] /= meanFactor
		}
	}
	return factors
}

// linearFit returns slope and intercept of the least-squares line y=a+b*x.
func linearFit(x, y []float64) (slope, intercept float64) {
	n := float64(len(x))
	if n == 0 {
		return 0, 0
	}
	var sx, sy, sxx, sxy float64
	for i := range x {
		sx += x[i]
		sy += y[i]
		sxx += x[i] * x[i]
		sxy += x[i] * y[i]
	}
	den := n*sxx - sx*sx
	if den == 0 {
		return 0, sy / n
	}
	slope = (n*sxy - sx*sy) / den
	intercept = (sy - slope*sx) / n
	return slope, intercept
}

// forecastSeries fits a weekly-seasonal + linear-trend model to one daily
// series and sums the next horizon days into a cycle Range. The interval is
// derived from the relative residual dispersion (std of relative errors).
func forecastSeries(dates []time.Time, values []float64, start time.Time, horizon int) domain.Range {
	n := len(values)
	if n == 0 || horizon <= 0 {
		return domain.Range{}
	}
	wf := weekdayFactors(dates, values)

	// Deseasonalise before fitting the trend.
	adj := make([]float64, n)
	for i := range values {
		f := wf[int(dates[i].Weekday())]
		if f <= 0 {
			f = 1
		}
		adj[i] = values[i] / f
	}
	xs := make([]float64, n)
	for i := range xs {
		xs[i] = float64(i)
	}
	slope, intercept := linearFit(xs, adj)

	// Relative residual dispersion on the raw scale.
	var relSq float64
	relCount := 0.0
	for i := range values {
		fittedAdj := intercept + slope*float64(i)
		fittedRaw := fittedAdj * wf[int(dates[i].Weekday())]
		if fittedRaw > 1e-9 {
			rel := (values[i] - fittedRaw) / fittedRaw
			relSq += rel * rel
			relCount++
		}
	}
	sigmaRel := 0.1
	if relCount > 0 {
		sigmaRel = math.Sqrt(relSq / relCount)
	}

	var base float64
	for j := 0; j < horizon; j++ {
		date := start.AddDate(0, 0, j)
		f := wf[int(date.Weekday())]
		if f <= 0 {
			f = 1
		}
		pred := (intercept + slope*float64(n+j)) * f
		if pred < 0 {
			pred = 0
		}
		base += pred
	}

	// Cycle-level uncertainty shrinks with the number of aggregated days; the
	// /sqrt(H/7) term keeps a weekly-scale residual interpretation.
	band := z80 * sigmaRel / math.Sqrt(math.Max(1, float64(horizon)/7))
	if band < minBand {
		band = minBand
	}
	if band > maxBand {
		band = maxBand
	}
	low := base * (1 - band)
	high := base * (1 + band)
	if low < 0 {
		low = 0
	}
	return domain.Range{Low: round2(low), Base: round2(base), High: round2(high)}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// scaleRange multiplies every endpoint of a Range by factor.
func scaleRange(r domain.Range, factor float64) domain.Range {
	return domain.Range{
		Low:  round2(r.Low * factor),
		Base: round2(r.Base * factor),
		High: round2(r.High * factor),
	}
}

// addRange accumulates ranges endpoint-wise.
func addRange(acc *domain.Range, r domain.Range) {
	acc.Low += r.Low
	acc.Base += r.Base
	acc.High += r.High
}
