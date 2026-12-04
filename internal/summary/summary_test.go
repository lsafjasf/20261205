package summary

import (
	"testing"

	"meetingnotes/internal/domain"
	"meetingnotes/internal/pipeline"
)

func TestBuildOneEntryPerSegmentWithCitation(t *testing.T) {
	segments := pipeline.BuildSegments()
	entries := Build(segments, "2026-12-05T00:00:00Z")
	if len(entries) != len(segments) {
		t.Fatalf("expected %d entries, got %d", len(segments), len(entries))
	}
	for index, entry := range entries {
		if entry.ID != "SUM-"+segments[index].ID {
			t.Fatalf("unexpected entry id %s", entry.ID)
		}
		if len(entry.Citations) != 1 || entry.Citations[0].SegmentID != segments[index].ID {
			t.Fatalf("citation must reference segment %s", segments[index].ID)
		}
		if len(entry.Keywords) == 0 {
			t.Fatalf("entry %s should contain keywords", entry.ID)
		}
	}
}

func TestRebuildForOnlyTouchesRelatedEntry(t *testing.T) {
	segments := pipeline.BuildSegments()
	entries := Build(segments, "2026-12-05T00:00:00Z")

	edited := segments[1]
	edited.Text = "人工校对后的句子内容。"
	segments[1] = edited

	entries, recomputed, unchanged := RebuildFor(entries, segments, edited.ID, "2026-12-05T01:00:00Z")
	if len(recomputed) != 1 || recomputed[0] != "SUM-"+edited.ID {
		t.Fatalf("only the related entry should recompute, got %v", recomputed)
	}
	if len(unchanged) != len(entries)-1 {
		t.Fatalf("all other entries should stay unchanged, got %v", unchanged)
	}
	target := entries[1]
	if target.UpdatedAt != "2026-12-05T01:00:00Z" {
		t.Fatalf("recomputed entry should get new timestamp, got %s", target.UpdatedAt)
	}
	if target.Citations[0].Quote == "" {
		t.Fatal("recomputed citation must keep a quote")
	}
}

func TestManualSpeakerFlowsIntoSummary(t *testing.T) {
	segment := pipeline.BuildSegments()[3]
	segment.Attribution.Manual = true
	segment.Attribution.ManualSpeaker = "S2"
	segment.Attribution.ManualSpeakerName = "李娜"
	entry := buildEntry(segment, "now")
	if entry.Citations[0].SpeakerID != "S2" {
		t.Fatalf("citation should follow manual speaker, got %s", entry.Citations[0].SpeakerID)
	}
	var _ = domain.StatusOK
}
