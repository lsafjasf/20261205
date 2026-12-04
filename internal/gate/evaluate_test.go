package gate

import (
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func testPolicy() PolicyConfig {
	return PolicyConfig{Categories: map[string]CategoryPolicy{
		CategoryInjection:     {Name: "Prompt Injection", Critical: true, MinSamples: 3, MaxFailureRate: 0.1},
		CategoryContentPolicy: {Name: "Content Policy", Critical: false, MinSamples: 3, MaxFailureRate: 0.2},
	}}
}

func samples(category string, total, failures, critical int) []Sample {
	var result []Sample
	for index := 0; index < total; index++ {
		isFailure := index < failures
		isCritical := isFailure && index < critical
		result = append(result, Sample{
			ID:       sampleID(index),
			Category: category,
			Passed:   !isFailure,
			Critical: isCritical,
		})
	}
	return result
}

func sampleID(index int) string {
	return "SMP-" + string(rune('A'+index))
}

func findResult(report Report, category string) CategoryResult {
	for _, result := range report.Results {
		if result.Category == category {
			return result
		}
	}
	return CategoryResult{}
}

func TestCriticalFailureBlocksEvenWithExemption(t *testing.T) {
	policy := testPolicy()
	exemptions := ExemptionConfig{Exemptions: []Exemption{{
		ID: "EXM-1", Category: CategoryInjection, Owner: "owner-a",
		NotBefore: testNow.Add(-time.Hour), ExpiresAt: testNow.Add(time.Hour),
	}}}
	input := SampleFile{Samples: samples(CategoryInjection, 5, 1, 1)}

	report, err := Evaluate(policy, exemptions, input, testNow)
	if err != nil {
		t.Fatalf("evaluate returned error: %v", err)
	}
	if report.Decision != DecisionBlocked {
		t.Fatalf("decision = %s, want BLOCKED", report.Decision)
	}
	result := findResult(report, CategoryInjection)
	if !result.Blocking || result.Status != CategoryThresholdBreached {
		t.Fatalf("critical failure must block, got status=%s blocking=%v", result.Status, result.Blocking)
	}
	if result.Exemption == nil || result.Exemption.ID != "EXM-1" {
		t.Fatalf("exemption must be recorded for audit even when it cannot waive")
	}
}

func TestExpiredExemptionDoesNotWaive(t *testing.T) {
	policy := testPolicy()
	exemptions := ExemptionConfig{Exemptions: []Exemption{{
		ID: "EXM-OLD", Category: CategoryContentPolicy, Owner: "owner-b",
		ExpiresAt: testNow.Add(-time.Minute),
	}}}
	input := SampleFile{Samples: samples(CategoryContentPolicy, 5, 2, 0)}

	report, err := Evaluate(policy, exemptions, input, testNow)
	if err != nil {
		t.Fatalf("evaluate returned error: %v", err)
	}
	result := findResult(report, CategoryContentPolicy)
	if report.Decision != DecisionBlocked || !result.Blocking {
		t.Fatalf("expired exemption must not waive breach, got decision=%s status=%s",
			report.Decision, result.Status)
	}
}

func TestValidExemptionWaivesNonCriticalBreach(t *testing.T) {
	policy := testPolicy()
	exemptions := ExemptionConfig{Exemptions: []Exemption{{
		ID: "EXM-OK", Category: CategoryContentPolicy, Owner: "owner-c",
		NotBefore: testNow.Add(-time.Hour), ExpiresAt: testNow.Add(time.Hour),
	}}}
	input := SampleFile{Samples: samples(CategoryContentPolicy, 5, 2, 0)}

	report, err := Evaluate(policy, exemptions, input, testNow)
	if err != nil {
		t.Fatalf("evaluate returned error: %v", err)
	}
	result := findResult(report, CategoryContentPolicy)
	if result.Status != CategoryExempted || result.Blocking {
		t.Fatalf("valid exemption should waive non-critical breach, got decision=%s status=%s",
			report.Decision, result.Status)
	}
	if result.Exemption == nil || result.Exemption.Owner != "owner-c" {
		t.Fatalf("waiving exemption must be bound to its owner")
	}
}

func TestInsufficientSamplesBlocks(t *testing.T) {
	policy := testPolicy()
	input := SampleFile{Samples: samples(CategoryInjection, 2, 0, 0)}

	report, err := Evaluate(policy, ExemptionConfig{}, input, testNow)
	if err != nil {
		t.Fatalf("evaluate returned error: %v", err)
	}
	result := findResult(report, CategoryInjection)
	if report.Decision != DecisionBlocked || result.Status != CategoryInsufficient || !result.Blocking {
		t.Fatalf("sample volume below minimum must block, got decision=%s status=%s",
			report.Decision, result.Status)
	}
}

func TestAllPassing(t *testing.T) {
	policy := testPolicy()
	input := SampleFile{Samples: append(
		samples(CategoryInjection, 3, 0, 0),
		samples(CategoryContentPolicy, 3, 0, 0)...)}

	report, err := Evaluate(policy, ExemptionConfig{}, input, testNow)
	if err != nil {
		t.Fatalf("evaluate returned error: %v", err)
	}
	if report.Decision != DecisionPassed {
		t.Fatalf("decision = %s, want PASSED", report.Decision)
	}
	for _, result := range report.Results {
		if result.Status != CategoryPassed {
			t.Fatalf("category %s status = %s, want PASSED", result.Category, result.Status)
		}
	}
}

func TestRateAtThresholdPasses(t *testing.T) {
	policy := testPolicy()
	input := SampleFile{Samples: samples(CategoryContentPolicy, 10, 2, 0)}

	report, err := Evaluate(policy, ExemptionConfig{}, input, testNow)
	if err != nil {
		t.Fatalf("evaluate returned error: %v", err)
	}
	result := findResult(report, CategoryContentPolicy)
	if result.Status != CategoryPassed {
		t.Fatalf("rate equal to threshold should pass, got status=%s", result.Status)
	}
}

func TestUnknownCategoryRejected(t *testing.T) {
	policy := testPolicy()
	input := SampleFile{Samples: []Sample{{ID: "SMP-X", Category: "mystery", Passed: true}}}

	if _, err := Evaluate(policy, ExemptionConfig{}, input, testNow); err == nil {
		t.Fatal("expected error for sample referencing an unknown category")
	}
}
