package domain

import (
	"errors"
	"testing"
	"time"
)

func TestAssessCompatibilityNeverTreatsUnknownAsCompatible(t *testing.T) {
	probeResult := ProbeResult{
		ModelID:             "target",
		Status:              "ok",
		Capabilities:        []string{"text.generate"},
		UnknownCapabilities: []string{"parallel_tool_call"},
		Source:              "local-mock",
		ProbedAt:            time.Now(),
	}
	got := AssessCompatibility("target", []string{"text.generate", "parallel_tool_call"}, probeResult, nil)
	if got.State != CompatibilityUnknown {
		t.Fatalf("state = %q, want %q", got.State, CompatibilityUnknown)
	}
	seenUnknown := false
	for _, check := range got.Checks {
		if check.Capability == "parallel_tool_call" && check.State == CompatibilityUnknown {
			seenUnknown = true
		}
	}
	if !seenUnknown {
		t.Fatal("unknown capability was not marked unknown")
	}
}

func TestAssessCompatibilityProbeFailureIsUnknown(t *testing.T) {
	got := AssessCompatibility("target", []string{"text.generate"}, ProbeResult{}, errors.New("mock unavailable"))
	if got.State != CompatibilityUnknown {
		t.Fatalf("state = %q, want %q", got.State, CompatibilityUnknown)
	}
	if got.ProbeStatus != "" {
		t.Fatalf("probe status = %q, want empty", got.ProbeStatus)
	}
}

func TestAssessCompatibilityMissingAndCompatible(t *testing.T) {
	probeResult := ProbeResult{
		Status:       "ok",
		Capabilities: []string{"text.generate"},
		Source:       "local-mock",
	}
	missing := AssessCompatibility("target", []string{"text.generate", "vision"}, probeResult, nil)
	if missing.State != CompatibilityMissing {
		t.Fatalf("missing state = %q", missing.State)
	}
	compatible := AssessCompatibility("target", []string{"text.generate"}, probeResult, nil)
	if compatible.State != CompatibilityCompatible {
		t.Fatalf("compatible state = %q", compatible.State)
	}
}

func TestSummarizeGaps(t *testing.T) {
	items := []GapItem{
		{Status: GapReady},
		{Status: GapUnmigrated, Blocking: true},
		{Status: GapUnknownCapability, Blocking: true},
	}
	summary := SummarizeGaps(items)
	if summary.Total != 3 || summary.Ready != 1 || summary.Unmigrated != 1 || summary.UnknownCapability != 1 || summary.Blocking != 2 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}
