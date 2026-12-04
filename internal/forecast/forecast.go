package forecast

import (
	"math"
	"time"

	"capacityplanner/internal/domain"
)

// intervalZ is the normal quantile used for forecast intervals (~95%).
const intervalZ = 1.96

func metricValues(samples []domain.Sample, metric domain.Metric) []float64 {
	values := make([]float64, len(samples))
	for i, s := range samples {
		switch metric {
		case domain.MetricRequests:
			values[i] = s.Requests
		case domain.MetricContext:
			values[i] = s.ContextTokens
		default:
			values[i] = s.Concurrency
		}
	}
	return values
}

// Series fits one metric and produces horizon forecast buckets with intervals.
func Series(samples []domain.Sample, metric domain.Metric, period, horizon int, bucket time.Duration) (domain.SeriesForecast, []domain.Anomaly) {
	values := metricValues(samples, metric)
	model, anomalies, anomalyIdx, residualSigma := Decompose(values, period, metric)
	for i, idx := range anomalyIdx {
		anomalies[i].Time = samples[idx].Time
	}

	buckets := make([]domain.BucketForecast, horizon)
	last := samples[len(samples)-1].Time
	for h := 1; h <= horizon; h++ {
		idx := len(values) + h - 1
		trend := model.intercept + model.slope*float64(idx)
		expected := trend * model.seasonality[idx%period]
		delta := intervalZ * residualSigma * math.Sqrt(float64(h))
		buckets[h-1] = domain.BucketForecast{
			Time:     last.Add(time.Duration(h) * bucket),
			Expected: expected,
			Lower:    math.Max(0, expected-delta),
			Upper:    expected + delta,
		}
	}

	return domain.SeriesForecast{
		Metric:      metric,
		Period:      period,
		Slope:       model.slope,
		Intercept:   model.intercept,
		Seasonality: model.seasonality,
		ResidualMAD: residualSigma / madToSigma,
		Buckets:     buckets,
	}, anomalies
}

// Build runs the full forecast over all three metrics.
func Build(samples []domain.Sample, period, horizon int, bucket time.Duration, now time.Time) domain.ForecastDocument {
	metrics := []domain.Metric{domain.MetricRequests, domain.MetricContext, domain.MetricConcur}
	doc := domain.ForecastDocument{
		GeneratedAt: now,
		Horizon:     horizon,
		Bucket:      bucket,
		Series:      make([]domain.SeriesForecast, 0, len(metrics)),
		Anomalies:   []domain.Anomaly{},
	}
	for _, metric := range metrics {
		series, anomalies := Series(samples, metric, period, horizon, bucket)
		doc.Series = append(doc.Series, series)
		doc.Anomalies = append(doc.Anomalies, anomalies...)
	}
	return doc
}
