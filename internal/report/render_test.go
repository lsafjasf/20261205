package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"capacityplanner/internal/domain"
	"capacityplanner/internal/planner"
)

func TestRenderContainsPlanData(t *testing.T) {
	plan := domain.PlanDocument{
		GeneratedAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC),
		Model:       "test-model",
		Horizon:     2,
		Bucket:      time.Hour,
		Tiers:       planner.DefaultTiers(),
		Buckets: []domain.BucketPlan{
			{
				Time:  time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC),
				Model: "test-model", CapacitySource: "forecast",
				DemandRPM: 1000, EffectiveRPM: 1200,
				DemandTPM: 2_000_000, EffectiveTPM: 2_400_000,
				DemandConcur: 10, EffectiveConcur: 12,
				MaxUtilization: 0.83, DegradationTier: 1,
			},
			{
				Time:  time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
				Model: "test-model", CapacitySource: "lock", LockID: "L9",
				DemandRPM: 2000, EffectiveRPM: 1500,
				DemandTPM: 4_000_000, EffectiveTPM: 3_000_000,
				DemandConcur: 25, EffectiveConcur: 18,
				MaxUtilization: 1.33, DegradationTier: 3, CappedByQuota: true,
			},
		},
		Anomalies: []domain.Anomaly{{
			Time:   time.Date(2026, 12, 4, 14, 0, 0, 0, time.UTC),
			Metric: domain.MetricRequests, Value: 3000, Baseline: 1000, ZScore: 4.2,
		}},
		LockSummary: []domain.LockedCapacity{{
			ID: "L9", RPM: 1500, TPM: 3_000_000, Concurrency: 18, Reason: "测试锁定",
		}},
	}

	var buf bytes.Buffer
	if err := Render(&buf, plan); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		"test-model", "<svg", "L9", "测试锁定", "熔断保核心",
		"已触配额上限", "3000", "1000",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("rendered page missing %q", want)
		}
	}
	if strings.Contains(html, "{{") {
		t.Fatal("template markers leaked into output")
	}
}

func TestLineChartWellFormed(t *testing.T) {
	svg := LineChart("测试图", []string{"a", "b", "c"}, []seriesLine{
		{label: "x", color: "#f00", values: []float64{1, 2, 3}},
	})
	if !strings.HasPrefix(svg, "<svg") || !strings.HasSuffix(svg, "</svg>") {
		t.Fatalf("chart not well formed: %s", svg[:40])
	}
}
