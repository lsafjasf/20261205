package mocklatency

import (
	"testing"
	"time"

	"sloagent/internal/slo"
)

func thresholdForMock() slo.Threshold {
	return slo.Threshold{
		FeatureType: "code", ContextBucket: "large", Percentile: 95, TotalP95Ms: 1580,
		Stages: []slo.StageTarget{
			{Stage: slo.StageQueue, TargetP95Ms: 180},
			{Stage: slo.StageInference, TargetP95Ms: 1100},
			{Stage: slo.StageStream, TargetP95Ms: 300},
		},
	}
}

func TestHealthySampleStaysBelowTarget(t *testing.T) {
	gen := New(42)
	threshold := thresholdForMock()
	sample := gen.Healthy(threshold, 1, time.Unix(1000, 0))

	if sample.QueueMs >= 180 || sample.InferenceMs >= 1100 || sample.StreamMs >= 300 {
		t.Fatalf("healthy sample breached stage target: %+v", sample)
	}
	if sample.TotalMs() >= threshold.TotalP95Ms {
		t.Fatalf("healthy total %d >= target %d", sample.TotalMs(), threshold.TotalP95Ms)
	}
}

func TestBreachSampleExceedsEveryStage(t *testing.T) {
	gen := New(42)
	threshold := thresholdForMock()
	sample := gen.Breach(threshold, 1, time.Unix(1000, 0))

	if sample.QueueMs <= 180 {
		t.Fatalf("queue %d should exceed 180", sample.QueueMs)
	}
	if sample.InferenceMs <= 1100 {
		t.Fatalf("inference %d should exceed 1100", sample.InferenceMs)
	}
	if sample.StreamMs <= 300 {
		t.Fatalf("stream %d should exceed 300", sample.StreamMs)
	}
	if sample.TotalMs() <= threshold.TotalP95Ms {
		t.Fatalf("breach total %d should exceed %d", sample.TotalMs(), threshold.TotalP95Ms)
	}
}

func TestGeneratorDeterministicWithSeed(t *testing.T) {
	threshold := thresholdForMock()
	first := New(7).Healthy(threshold, 1, time.Unix(1, 0))
	second := New(7).Healthy(threshold, 1, time.Unix(1, 0))
	if first != second {
		t.Fatalf("seeded generator must be deterministic: %+v vs %+v", first, second)
	}
}
