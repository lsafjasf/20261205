package slo

import "testing"

func testThreshold() Threshold {
	return Threshold{
		FeatureType:   "chat",
		ContextBucket: "small",
		Percentile:    95,
		TotalP95Ms:    100,
		Stages: []StageTarget{
			{Stage: StageQueue, TargetP95Ms: 30},
			{Stage: StageInference, TargetP95Ms: 40},
			{Stage: StageStream, TargetP95Ms: 30},
		},
	}
}

func testProtection() Protection {
	return Protection{
		MinSamples:            5,
		WindowSampleLimit:     10,
		WindowDurationSeconds: 120,
		AutoDegradeEnabled:    true,
		CooldownSeconds:       300,
	}
}

func healthySample(id int64) Sample {
	return Sample{
		ID: id, FeatureType: "chat", ContextBucket: "small",
		AtUnixMs: 1000 + id, QueueMs: 10, InferenceMs: 20, StreamMs: 10,
	}
}

func breachSample(id int64) Sample {
	return Sample{
		ID: id, FeatureType: "chat", ContextBucket: "small",
		AtUnixMs: 1000 + id, QueueMs: 40, InferenceMs: 80, StreamMs: 40,
	}
}

func TestEvaluateSuppressesWhenInsufficient(t *testing.T) {
	collector := NewCollector(testProtection(), []Threshold{testThreshold()})
	for i := int64(1); i <= 4; i++ {
		if err := collector.Record(breachSample(i)); err != nil {
			t.Fatal(err)
		}
	}

	evaluation, record := collector.Evaluate("chat/small", unixTime(1000))
	if evaluation.Sufficient {
		t.Fatal("bucket must be marked insufficient")
	}
	if record == nil || record.Action != ActionSuppressed || record.Degraded {
		t.Fatalf("expected suppression record, got %+v", record)
	}
	if len(collector.Records()) != 1 {
		t.Fatalf("records = %d, want 1", len(collector.Records()))
	}
}

func TestEvaluateDegradesOnBreachWithEnoughSamples(t *testing.T) {
	collector := NewCollector(testProtection(), []Threshold{testThreshold()})
	for i := int64(1); i <= 5; i++ {
		if err := collector.Record(breachSample(i)); err != nil {
			t.Fatal(err)
		}
	}

	evaluation, record := collector.Evaluate("chat/small", unixTime(1000))
	if !evaluation.Sufficient {
		t.Fatal("bucket must be marked sufficient")
	}
	if !evaluation.TotalBreach || len(evaluation.BreachedStages) != 3 {
		t.Fatalf("expected total + 3 stage breaches, got %+v", evaluation)
	}
	if record == nil || !record.Degraded || record.Action != ActionDegraded {
		t.Fatalf("expected degradation record, got %+v", record)
	}
}

func TestEvaluateHealthyBucketNoRecord(t *testing.T) {
	collector := NewCollector(testProtection(), []Threshold{testThreshold()})
	for i := int64(1); i <= 5; i++ {
		if err := collector.Record(healthySample(i)); err != nil {
			t.Fatal(err)
		}
	}

	evaluation, record := collector.Evaluate("chat/small", unixTime(1000))
	if !evaluation.Sufficient || evaluation.AnyBreach() {
		t.Fatalf("healthy bucket mis-evaluated: %+v", evaluation)
	}
	if record != nil {
		t.Fatalf("healthy bucket must not create records, got %+v", record)
	}
}

func TestEvaluateCooldownSkipsSecondDegradation(t *testing.T) {
	collector := NewCollector(testProtection(), []Threshold{testThreshold()})
	for i := int64(1); i <= 5; i++ {
		_ = collector.Record(breachSample(i))
	}

	first := unixTime(1000)
	if _, record := collector.Evaluate("chat/small", first); record == nil || !record.Degraded {
		t.Fatal("first breach must degrade")
	}
	second := first.Add(60 * 1e9)
	_, record := collector.Evaluate("chat/small", second)
	if record == nil || record.Action != ActionCooldown || record.Degraded {
		t.Fatalf("second breach within cooldown must be skipped, got %+v", record)
	}
}

func TestEvaluateDisabledAutoDegrade(t *testing.T) {
	protection := testProtection()
	protection.AutoDegradeEnabled = false
	collector := NewCollector(protection, []Threshold{testThreshold()})
	for i := int64(1); i <= 5; i++ {
		_ = collector.Record(breachSample(i))
	}

	if _, record := collector.Evaluate("chat/small", unixTime(1000)); record != nil {
		t.Fatalf("auto-degrade disabled must not create records, got %+v", record)
	}
}

func TestRecordUnknownBucketRejected(t *testing.T) {
	collector := NewCollector(testProtection(), []Threshold{testThreshold()})
	err := collector.Record(Sample{FeatureType: "chat", ContextBucket: "unknown"})
	if err == nil {
		t.Fatal("unknown bucket must be rejected")
	}
}
