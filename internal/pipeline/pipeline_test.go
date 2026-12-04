package pipeline

import (
	"testing"

	"meetingnotes/internal/domain"
)

func TestBuildSegmentsAlignsAndFlags(t *testing.T) {
	segments := BuildSegments()
	if len(segments) != 5 {
		t.Fatalf("expected 5 segments after merge, got %d", len(segments))
	}

	first := segments[0]
	if first.ID != "SEG1" {
		t.Fatalf("unexpected first segment id: %s", first.ID)
	}
	if len(first.SourceTurns) != 2 || first.SourceTurns[0] != "T1" || first.SourceTurns[1] != "T2" {
		t.Fatalf("T1/T2 should be merged, got source turns %v", first.SourceTurns)
	}
	if len(first.MergedFrom) != 2 {
		t.Fatalf("merged provenance should keep two raw ids, got %v", first.MergedFrom)
	}
	if first.StartMS != 0 || first.EndMS != 4750 {
		t.Fatalf("merged time span mismatch: %d-%d", first.StartMS, first.EndMS)
	}
	if first.StartClock != "00:00:00.000" {
		t.Fatalf("unexpected start clock: %s", first.StartClock)
	}
}

func TestLowConfidenceWordIsPending(t *testing.T) {
	segments := BuildSegments()
	target := findSegmentByTurn(segments, "T3")
	if target == nil {
		t.Fatal("segment for T3 not found")
	}
	if target.Status != domain.StatusLowConf {
		t.Fatalf("expected low_confidence status, got %s", target.Status)
	}
	foundPending := false
	for _, word := range target.Words {
		if word.Text == "预算" {
			foundPending = word.Pending
			if word.Confidence >= domain.WordConfidenceFloor {
				t.Fatalf("budget word should be below confidence floor: %f", word.Confidence)
			}
		}
	}
	if !foundPending {
		t.Fatal("low-confidence word 预算 must remain pending")
	}
}

func TestLowConfidenceSegmentIsNotMerged(t *testing.T) {
	segments := BuildSegments()
	for _, segment := range segments {
		if segment.LowConfidence && len(segment.SourceTurns) > 1 {
			t.Fatalf("low-confidence segment %s was silently merged: %v", segment.ID, segment.SourceTurns)
		}
	}
}

func TestSpeakerConflictRequiresReview(t *testing.T) {
	segments := BuildSegments()
	target := findSegmentByTurn(segments, "T4")
	if target == nil {
		t.Fatal("segment for T4 not found")
	}
	if !target.Attribution.Conflict {
		t.Fatal("T4 should carry a speaker conflict")
	}
	if target.Status != domain.StatusConflict {
		t.Fatalf("expected speaker_conflict status, got %s", target.Status)
	}
	if target.Attribution.OriginalSpeaker != "S3" {
		t.Fatalf("original mock speaker should be preserved, got %s", target.Attribution.OriginalSpeaker)
	}
	if len(target.Attribution.Candidates) != 3 {
		t.Fatalf("conflicting segment must expose all candidates, got %d", len(target.Attribution.Candidates))
	}
}

func TestConflictSegmentIsNotMerged(t *testing.T) {
	segments := BuildSegments()
	target := findSegmentByTurn(segments, "T4")
	if target == nil || len(target.SourceTurns) != 1 {
		t.Fatalf("conflict segment must stay isolated, got %+v", target)
	}
}

func findSegmentByTurn(segments []domain.Segment, turnID string) *domain.Segment {
	for index := range segments {
		for _, sourceTurn := range segments[index].SourceTurns {
			if sourceTurn == turnID {
				return &segments[index]
			}
		}
	}
	return nil
}
