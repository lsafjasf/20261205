package service

import (
	"testing"

	"meetingnotes/internal/domain"
	"meetingnotes/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	meetingStore := store.New(t.TempDir())
	service := New(meetingStore)
	return service
}

func TestBootstrapPersistsJSONAndReusesMeeting(t *testing.T) {
	service := newTestService(t)
	meeting, err := service.Bootstrap("m1", "评审会")
	if err != nil {
		t.Fatal(err)
	}
	if len(meeting.Segments) != 5 || len(meeting.Summary) != 5 {
		t.Fatalf("bootstrap should align segments and build summary: %+v", meeting)
	}
	reloaded, err := service.Get("m1")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Title != "评审会" {
		t.Fatalf("persisted title mismatch: %s", reloaded.Title)
	}

	again, err := service.Bootstrap("m1", "其他标题")
	if err != nil {
		t.Fatal(err)
	}
	if again.Title != "评审会" {
		t.Fatal("re-bootstrap must not overwrite an existing meeting")
	}
}

func TestEditSegmentRecomputesOnlyRelatedSummary(t *testing.T) {
	service := newTestService(t)
	meeting, err := service.Bootstrap("m1", "评审会")
	if err != nil {
		t.Fatal(err)
	}
	target := meeting.Segments[1]

	updated, event, err := service.EditSegment("m1", target.ID, "人工修改后的会议句子。")
	if err != nil {
		t.Fatal(err)
	}
	if len(event.Recomputed) != 1 || event.Recomputed[0] != "SUM-"+target.ID {
		t.Fatalf("only related summary should recompute: %v", event.Recomputed)
	}
	if len(event.Unchanged) != len(updated.Summary)-1 {
		t.Fatalf("unrelated summaries must stay unchanged: %v", event.Unchanged)
	}
	found := false
	for _, entry := range updated.Summary {
		if entry.ID == "SUM-"+target.ID {
			found = true
			if entry.Citations[0].Quote != "人工修改后的会议句子。" {
				t.Fatalf("citation quote should follow edit, got %s", entry.Citations[0].Quote)
			}
		}
	}
	if !found {
		t.Fatal("related summary entry missing after edit")
	}
}

func TestConfirmWordClearsPendingAndPersists(t *testing.T) {
	service := newTestService(t)
	if _, err := service.Bootstrap("m1", "评审会"); err != nil {
		t.Fatal(err)
	}
	var segmentID string
	var wordIndex int
	meeting, _ := service.Get("m1")
	for _, segment := range meeting.Segments {
		for index, word := range segment.Words {
			if word.Pending {
				segmentID = segment.ID
				wordIndex = index
			}
		}
	}
	if segmentID == "" {
		t.Fatal("mock dataset should contain a pending word")
	}

	updated, err := service.ConfirmWord("m1", segmentID, wordIndex, "预算")
	if err != nil {
		t.Fatal(err)
	}
	for _, segment := range updated.Segments {
		if segment.ID == segmentID {
			if segment.HasPendingWord() || segment.LowConfidence {
				t.Fatal("pending flag and low-confidence state must clear after confirmation")
			}
			if segment.Status != domain.StatusOK {
				t.Fatalf("segment should return to ok, got %s", segment.Status)
			}
		}
	}
	reloaded, err := service.Get("m1")
	if err != nil {
		t.Fatal(err)
	}
	for _, segment := range reloaded.Segments {
		if segment.ID == segmentID && segment.HasPendingWord() {
			t.Fatal("confirmed word must be persisted as non-pending")
		}
	}
}

func TestAssignSpeakerKeepsOriginalAttribution(t *testing.T) {
	service := newTestService(t)
	if _, err := service.Bootstrap("m1", "评审会"); err != nil {
		t.Fatal(err)
	}
	meeting, _ := service.Get("m1")
	conflictID := ""
	for _, segment := range meeting.Segments {
		if segment.Attribution.Conflict {
			conflictID = segment.ID
		}
	}
	if conflictID == "" {
		t.Fatal("mock dataset should contain a speaker conflict")
	}

	updated, err := service.AssignSpeaker("m1", conflictID, "S2", "人工核对音色后确认")
	if err != nil {
		t.Fatal(err)
	}
	for _, segment := range updated.Segments {
		if segment.ID != conflictID {
			continue
		}
		if segment.Attribution.OriginalSpeaker != "S3" {
			t.Fatalf("original speaker marker must be preserved, got %s", segment.Attribution.OriginalSpeaker)
		}
		if !segment.Attribution.Manual || segment.Attribution.ManualSpeaker != "S2" {
			t.Fatal("manual attribution must be recorded")
		}
		if segment.Attribution.SpeakerID != "S3" {
			t.Fatalf("auto mock decision must remain intact, got %s", segment.Attribution.SpeakerID)
		}
		if segment.EffectiveSpeaker() != "S2" {
			t.Fatal("effective speaker should follow the manual decision")
		}
		if !segment.Attribution.Resolved {
			t.Fatal("resolved conflict should be marked resolved while keeping the auto flag")
		}
	}
	if _, err := service.AssignSpeaker("m1", conflictID, "S9", ""); err == nil {
		t.Fatal("unknown speaker id should be rejected")
	}
}
