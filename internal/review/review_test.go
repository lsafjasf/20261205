package review

import (
	"testing"
	"time"

	"review-sampler/internal/model"
	"review-sampler/internal/sampler"
)

func buildLibrary(t *testing.T) []model.Sample {
	t.Helper()
	mk := func(id string, success bool) model.Sample {
		s := model.Sample{
			ID:          id,
			Prompt:      "p-" + id,
			Output:      "o-" + id,
			Model:       "m1",
			FailureType: "hallucination",
			RiskLevel:   "high",
			Success:     success,
		}
		if success {
			s.FailureType = ""
			s.RiskLevel = "low"
		}
		s.Fingerprint = sampler.Fingerprint(s)
		return s
	}
	a := mk("a", false)
	b := a
	b.ID = "b"
	b.Fingerprint = sampler.Fingerprint(b)
	return []model.Sample{a, b, mk("c", true)}
}

func TestApplyWritesBackRejectionAndMergesDupes(t *testing.T) {
	library := buildLibrary(t)
	merged, merges := sampler.MergeDedup(library)
	if len(merges) != 1 {
		t.Fatalf("expected one merge group, got %d", len(merges))
	}

	decisions := []model.Decision{
		{SampleID: "a", Decision: DecisionRejected, Reason: "bad", Reviewer: "r1"},
		{SampleID: "c", Decision: DecisionApproved, Reason: "ok", Reviewer: "r1"},
		{SampleID: "zzz", Decision: DecisionRejected, Reason: "skip"},
	}
	sampledIDs := []string{"a", "c"}

	library, evalSet, result, err := Apply(
		merged, []model.EvalCase{}, decisions, sampledIDs, time.Now())
	if err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	if len(result.Applied) != 2 || len(result.Skipped) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.RejectedWritten != 1 || len(evalSet) != 1 {
		t.Fatalf("expected one eval entry, got %d", len(evalSet))
	}
	entry := evalSet[0]
	if entry.SourceID != "a" {
		t.Fatalf("source id = %s, want a", entry.SourceID)
	}
	if len(entry.MergedIDs) != 1 || entry.MergedIDs[0] != "b" {
		t.Fatalf("merged ids not carried into eval set: %v", entry.MergedIDs)
	}

	for _, s := range library {
		switch s.ID {
		case "a":
			if s.Status != model.StatusRejected || s.Review == nil {
				t.Fatalf("sample a not marked rejected: %+v", s)
			}
		case "c":
			if s.Status != model.StatusApproved {
				t.Fatalf("sample c not marked approved: %+v", s)
			}
		}
	}
}

func TestApplyIsIdempotent(t *testing.T) {
	library := buildLibrary(t)
	merged, _ := sampler.MergeDedup(library)
	decisions := []model.Decision{
		{SampleID: "a", Decision: DecisionRejected, Reason: "bad", Reviewer: "r1"},
	}
	now := time.Now()

	_, evalSet, _, err := Apply(merged, []model.EvalCase{}, decisions,
		[]string{"a"}, now)
	if err != nil {
		t.Fatalf("first apply: %v", err)
	}
	_, evalSet2, result, err := Apply(merged, evalSet, decisions,
		[]string{"a"}, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if len(evalSet2) != 1 {
		t.Fatalf("eval set grew on second apply: %d entries", len(evalSet2))
	}
	if result.RejectedWritten != 1 {
		t.Fatalf("rejected count = %d, want 1", result.RejectedWritten)
	}
}

func TestApplyRejectsUnknownDecision(t *testing.T) {
	library := buildLibrary(t)
	decisions := []model.Decision{
		{SampleID: "a", Decision: "maybe"},
	}
	_, _, _, err := Apply(library, nil, decisions, []string{"a"}, time.Now())
	if err == nil {
		t.Fatal("expected error for invalid decision")
	}
}
