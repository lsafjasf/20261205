package service

import (
	"time"

	"meetingnotes/internal/domain"
	"meetingnotes/internal/mockdata"
	"meetingnotes/internal/pipeline"
	"meetingnotes/internal/store"
	"meetingnotes/internal/summary"
)

// Service coordinates the mock pipeline, JSON persistence and recomputation.
type Service struct {
	store *store.Store
	now   func() time.Time
}

func New(store *store.Store) *Service {
	return &Service{store: store, now: time.Now}
}

func (service *Service) timestamp() string {
	return service.now().UTC().Format(time.RFC3339)
}

// Bootstrap builds a meeting from the local mock sources and persists it.
func (service *Service) Bootstrap(meetingID, title string) (*domain.Meeting, error) {
	if existing, err := service.store.Load(meetingID); err == nil {
		return existing, nil
	}
	now := service.timestamp()
	segments := pipeline.BuildSegments()
	meeting := &domain.Meeting{
		ID:              meetingID,
		Title:           title,
		CreatedAt:       now,
		UpdatedAt:       now,
		Segments:        segments,
		Summary:         summary.Build(segments, now),
		SpeakerRegistry: mockdata.SpeakerRegistry,
	}
	if err := service.store.Save(meeting); err != nil {
		return nil, err
	}
	return meeting, nil
}

func (service *Service) Get(meetingID string) (*domain.Meeting, error) {
	return service.store.Load(meetingID)
}

// ListSpeakers returns the registry of speakers used by the mock pipeline.
func (service *Service) ListSpeakers() (map[string]string, error) {
	return mockdata.SpeakerRegistry, nil
}

// EditSegment replaces segment text and recomputes only related summary data.
func (service *Service) EditSegment(meetingID, segmentID, newText string) (*domain.Meeting, domain.RecomputeEvent, error) {
	meeting, err := service.store.Load(meetingID)
	if err != nil {
		return nil, domain.RecomputeEvent{}, err
	}
	now := service.timestamp()
	for index := range meeting.Segments {
		if meeting.Segments[index].ID != segmentID {
			continue
		}
		meeting.Segments[index].Text = newText
		var recomputed, unchanged []string
		meeting.Summary, recomputed, unchanged = summary.RebuildFor(
			meeting.Summary, meeting.Segments, segmentID, now)
		event := domain.RecomputeEvent{
			At:         now,
			SegmentID:  segmentID,
			Reason:     "segment_text_edited",
			Recomputed: recomputed,
			Unchanged:  unchanged,
		}
		meeting.RecomputeLog = append(meeting.RecomputeLog, event)
		meeting.UpdatedAt = now
		if err := service.store.Save(meeting); err != nil {
			return nil, domain.RecomputeEvent{}, err
		}
		return meeting, event, nil
	}
	return nil, domain.RecomputeEvent{}, ErrSegmentNotFound(segmentID)
}

// ConfirmWord clears the pending flag of one low-confidence word.
func (service *Service) ConfirmWord(meetingID, segmentID string, wordIndex int, correctedText string) (*domain.Meeting, error) {
	meeting, err := service.store.Load(meetingID)
	if err != nil {
		return nil, err
	}
	now := service.timestamp()
	for segmentIndex := range meeting.Segments {
		segment := &meeting.Segments[segmentIndex]
		if segment.ID != segmentID {
			continue
		}
		if wordIndex < 0 || wordIndex >= len(segment.Words) {
			return nil, ErrWordIndexOutOfRange(segmentID, wordIndex)
		}
		if correctedText != "" {
			segment.Words[wordIndex].Text = correctedText
		}
		segment.Words[wordIndex].Pending = false
		segment.LowConfidence = segment.HasPendingWord()
		segment.Text = domain.JoinText(segment.Words)
		segment.Status = recomputeStatus(*segment)
		refreshSegment(segment)
		var recomputed []string
		meeting.Summary, recomputed, _ = summary.RebuildFor(
			meeting.Summary, meeting.Segments, segmentID, now)
		meeting.RecomputeLog = append(meeting.RecomputeLog, domain.RecomputeEvent{
			At:         now,
			SegmentID:  segmentID,
			Reason:     "low_confidence_word_confirmed",
			Recomputed: recomputed,
		})
		meeting.UpdatedAt = now
		if err := service.store.Save(meeting); err != nil {
			return nil, err
		}
		return meeting, nil
	}
	return nil, ErrSegmentNotFound(segmentID)
}

// AssignSpeaker records a manual speaker decision while keeping the original
// mock attribution visible. Conflicts must be resolved through this method.
func (service *Service) AssignSpeaker(meetingID, segmentID, speakerID, note string) (*domain.Meeting, error) {
	meeting, err := service.store.Load(meetingID)
	if err != nil {
		return nil, err
	}
	name, ok := meeting.SpeakerRegistry[speakerID]
	if !ok {
		return nil, ErrUnknownSpeaker(speakerID)
	}
	now := service.timestamp()
	for index := range meeting.Segments {
		segment := &meeting.Segments[index]
		if segment.ID != segmentID {
			continue
		}
		segment.Attribution.Manual = true
		segment.Attribution.ManualSpeaker = speakerID
		segment.Attribution.ManualSpeakerName = name
		segment.Attribution.ManualNote = note
		segment.Attribution.Resolved = true
		segment.Status = recomputeStatus(*segment)
		var recomputed []string
		meeting.Summary, recomputed, _ = summary.RebuildFor(
			meeting.Summary, meeting.Segments, segmentID, now)
		meeting.RecomputeLog = append(meeting.RecomputeLog, domain.RecomputeEvent{
			At:        now,
			SegmentID: segmentID,
			Reason: "manual_speaker_assignment" +
				noteSuffix(note),
			Recomputed: recomputed,
		})
		meeting.UpdatedAt = now
		if err := service.store.Save(meeting); err != nil {
			return nil, err
		}
		return meeting, nil
	}
	return nil, ErrSegmentNotFound(segmentID)
}

func refreshSegment(segment *domain.Segment) {
	segment.StartClock = domain.Clock(segment.StartMS)
	segment.EndClock = domain.Clock(segment.EndMS)
}

func recomputeStatus(segment domain.Segment) string {
	conflictActive := segment.Attribution.Conflict && !segment.Attribution.Resolved
	switch {
	case segment.LowConfidence && conflictActive:
		return domain.StatusBoth
	case segment.LowConfidence:
		return domain.StatusLowConf
	case conflictActive:
		return domain.StatusConflict
	default:
		return domain.StatusOK
	}
}

func noteSuffix(note string) string {
	if note == "" {
		return ""
	}
	return ":" + note
}
