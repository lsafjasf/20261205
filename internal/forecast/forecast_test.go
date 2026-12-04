package forecast

import (
	"math"
	"testing"
	"time"

	"capacityplanner/internal/domain"
	"capacityplanner/internal/mock"
)

func TestLinearTrend(t *testing.T) {
	values := []float64{1, 2, 3, 4, 5}
	slope, intercept := linearTrend(values)
	if math.Abs(slope-1) > 1e-9 || math.Abs(intercept-1) > 1e-9 {
		t.Fatalf("got slope=%v intercept=%v, want 1 and 1", slope, intercept)
	}
}

func TestSeasonalIndicesMeanOne(t *testing.T) {
	values := []float64{2, 4, 2, 4, 2, 4, 2, 4}
	indices := seasonalIndices(values, 4, 0, 2)
	sum := 0.0
	for _, v := range indices {
		sum += v
	}
	if math.Abs(sum/2-1) > 1e-9 {
		t.Fatalf("seasonal mean = %v, want 1", sum/2)
	}
}

func TestAnomalyDetectionRecallsSpikes(t *testing.T) {
	start := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	samples, injected := mock.Generate(mock.Config{
		Start: start, Buckets: 336, Bucket: time.Hour,
		Period: 24, Seed: 42, AnomalyCount: 12,
	})
	values := make([]float64, len(samples))
	for i, s := range samples {
		values[i] = s.Requests
	}
	_, anomalies, idx, _ := Decompose(values, 24, domain.MetricRequests)

	injectedSet := map[time.Time]bool{}
	for _, a := range injected {
		if a.Metric == domain.MetricRequests {
			injectedSet[a.Time] = true
		}
	}
	hits := 0
	for _, i := range idx {
		if injectedSet[samples[i].Time] {
			hits++
		}
	}
	recall := float64(hits) / float64(len(injectedSet))
	if recall < 0.8 {
		t.Fatalf("anomaly recall = %.2f, want >= 0.8 (detected=%d injected=%d)",
			recall, len(anomalies), len(injectedSet))
	}
}

func TestForecastIntervalsAndHorizon(t *testing.T) {
	start := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	samples, _ := mock.Generate(mock.Config{
		Start: start, Buckets: 336, Bucket: time.Hour,
		Period: 24, Seed: 7, AnomalyCount: 8,
	})
	series, _ := Series(samples, domain.MetricRequests, 24, 48, time.Hour)
	if len(series.Buckets) != 48 {
		t.Fatalf("got %d buckets, want 48", len(series.Buckets))
	}
	for i, b := range series.Buckets {
		if !(b.Lower <= b.Expected && b.Expected <= b.Upper) {
			t.Fatalf("bucket %d interval invalid: %+v", i, b)
		}
		if b.Time != samples[len(samples)-1].Time.Add(time.Duration(i+1)*time.Hour) {
			t.Fatalf("bucket %d time mismatch", i)
		}
	}
}
