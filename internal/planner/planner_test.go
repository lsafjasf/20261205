package planner

import (
	"testing"
	"time"

	"capacityplanner/internal/domain"
)

func makeForecast(horizon int, start time.Time) domain.ForecastDocument {
	mk := func(metric domain.Metric, value float64) domain.SeriesForecast {
		buckets := make([]domain.BucketForecast, horizon)
		for i := range buckets {
			buckets[i] = domain.BucketForecast{
				Time:     start.Add(time.Duration(i) * time.Hour),
				Expected: value,
				Lower:    value * 0.9,
				Upper:    value * 1.1,
			}
		}
		return domain.SeriesForecast{Metric: metric, Period: 24, Buckets: buckets}
	}
	return domain.ForecastDocument{
		Horizon: horizon,
		Bucket:  time.Hour,
		Series: []domain.SeriesForecast{
			mk(domain.MetricRequests, 1000),
			mk(domain.MetricContext, 2000),
			mk(domain.MetricConcur, 20),
		},
	}
}

func TestLockOverridesForecast(t *testing.T) {
	start := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	forecastDoc := makeForecast(3, start)
	quota := domain.Quota{Model: "m", RPM: 5000, TPM: 9_000_000, MaxConcurrency: 100}
	locks := []domain.LockedCapacity{{
		ID: "L1", Model: "m",
		Start: start.Add(time.Hour), End: start.Add(3 * time.Hour),
		RPM: 700, TPM: 1_000_000, Concurrency: 10,
	}}

	plan := Build(forecastDoc, quota, locks, start)
	if plan.Buckets[0].CapacitySource != "forecast" {
		t.Fatalf("bucket 0 should be forecast-driven, got %s", plan.Buckets[0].CapacitySource)
	}
	b1 := plan.Buckets[1]
	if b1.CapacitySource != "lock" || b1.LockID != "L1" {
		t.Fatalf("bucket 1 should use lock L1, got source=%s id=%s", b1.CapacitySource, b1.LockID)
	}
	if b1.EffectiveRPM != 700 || b1.EffectiveTPM != 1_000_000 || b1.EffectiveConcur != 10 {
		t.Fatalf("lock values not applied: %+v", b1)
	}
	// 推荐值仍保留预测结果，锁定只覆盖有效容量。
	if b1.RecommendedRPM != 1100 {
		t.Fatalf("recommended RPM = %v, want forecast upper 1100", b1.RecommendedRPM)
	}
}

func TestQuotaCapsEffectiveCapacity(t *testing.T) {
	start := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	forecastDoc := makeForecast(1, start)
	quota := domain.Quota{Model: "m", RPM: 500, TPM: 1_000_000, MaxConcurrency: 5}
	plan := Build(forecastDoc, quota, nil, start)
	b := plan.Buckets[0]
	if !b.CappedByQuota || b.EffectiveRPM != 500 || b.EffectiveConcur != 5 {
		t.Fatalf("quota cap not applied: %+v", b)
	}
}

func TestTieredDegradation(t *testing.T) {
	tiers := DefaultTiers()
	cases := []struct {
		util float64
		want int
	}{
		{0.5, 0}, {0.8, 1}, {0.9, 1}, {0.95, 2}, {1.05, 2}, {1.1, 3}, {1.5, 3},
	}
	for _, tc := range cases {
		if got := tierFor(tiers, tc.util); got != tc.want {
			t.Fatalf("util %.2f -> tier %d, want %d", tc.util, got, tc.want)
		}
	}
}
