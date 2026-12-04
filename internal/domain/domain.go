package domain

import (
	"fmt"
	"strings"
)

// Confidence thresholds used by the local mock pipeline.
const (
	WordConfidenceFloor    = 0.75 // below this a word is flagged for review
	AttributionFloor       = 0.70 // below this the attribution needs review
	AttributionConflictGap = 0.15 // top-2 candidate gap below this is a conflict
)

// Segment status values.
const (
	StatusOK       = "ok"
	StatusLowConf  = "low_confidence"
	StatusConflict = "speaker_conflict"
	StatusBoth     = "low_confidence_and_conflict"
)

// Word is one transcript token with its own time span and confidence.
type Word struct {
	Text       string  `json:"text"`
	StartMS    int64   `json:"start_ms"`
	EndMS      int64   `json:"end_ms"`
	Confidence float64 `json:"confidence"`
	Pending    bool    `json:"pending"`
}

// SpeakerAttribution is the mock diarization decision for a transcript turn.
type SpeakerAttribution struct {
	SpeakerID         string             `json:"speaker_id"`
	SpeakerName       string             `json:"speaker_name"`
	Confidence        float64            `json:"confidence"`
	Candidates        []SpeakerCandidate `json:"candidates"`
	Conflict          bool               `json:"conflict"`
	OriginalSpeaker   string             `json:"original_speaker"`
	Resolved          bool               `json:"resolved"`
	Manual            bool               `json:"manual"`
	ManualSpeaker     string             `json:"manual_speaker,omitempty"`
	ManualSpeakerName string             `json:"manual_speaker_name,omitempty"`
	ManualNote        string             `json:"manual_note,omitempty"`
}

// SpeakerCandidate is one candidate in a diarization decision.
type SpeakerCandidate struct {
	SpeakerID   string  `json:"speaker_id"`
	SpeakerName string  `json:"speaker_name"`
	Score       float64 `json:"score"`
}

// Segment is an aligned, display-ready transcript segment.
type Segment struct {
	ID            string             `json:"id"`
	StartMS       int64              `json:"start_ms"`
	EndMS         int64              `json:"end_ms"`
	StartClock    string             `json:"start_clock"`
	EndClock      string             `json:"end_clock"`
	Words         []Word             `json:"words"`
	Text          string             `json:"text"`
	Attribution   SpeakerAttribution `json:"attribution"`
	Status        string             `json:"status"`
	LowConfidence bool               `json:"low_confidence"`
	MergedFrom    []string           `json:"merged_from"`
	SourceTurns   []string           `json:"source_turns"`
}

// Citation points back at the segment a summary entry is derived from.
type Citation struct {
	SegmentID  string `json:"segment_id"`
	SpeakerID  string `json:"speaker_id"`
	StartMS    int64  `json:"start_ms"`
	EndMS      int64  `json:"end_ms"`
	StartClock string `json:"start_clock"`
	Quote      string `json:"quote"`
}

// SummaryEntry is one derived summary point with the citations it depends on.
type SummaryEntry struct {
	ID             string     `json:"id"`
	Headline       string     `json:"headline"`
	Keywords       []string   `json:"keywords"`
	Citations      []Citation `json:"citations"`
	SourceSegments []string   `json:"source_segments"`
	UpdatedAt      string     `json:"updated_at"`
}

// RecomputeEvent records an incremental recompute after a user edit.
type RecomputeEvent struct {
	At         string   `json:"at"`
	SegmentID  string   `json:"segment_id"`
	Reason     string   `json:"reason"`
	Recomputed []string `json:"recomputed_summary_ids"`
	Unchanged  []string `json:"unchanged_summary_ids"`
}

// Meeting is the full aggregate persisted as JSON.
type Meeting struct {
	ID              string            `json:"id"`
	Title           string            `json:"title"`
	CreatedAt       string            `json:"created_at"`
	UpdatedAt       string            `json:"updated_at"`
	Segments        []Segment         `json:"segments"`
	Summary         []SummaryEntry    `json:"summary"`
	RecomputeLog    []RecomputeEvent  `json:"recompute_log"`
	SpeakerRegistry map[string]string `json:"speaker_registry"`
}

// JoinText rebuilds display text from words.
func JoinText(words []Word) string {
	parts := make([]string, 0, len(words))
	for _, word := range words {
		parts = append(parts, word.Text)
	}
	return strings.Join(parts, "")
}

// Clock formats milliseconds as HH:MM:SS.mmm.
func Clock(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	millis := ms % 1000
	totalSeconds := ms / 1000
	seconds := totalSeconds % 60
	totalMinutes := totalSeconds / 60
	minutes := totalMinutes % 60
	hours := totalMinutes / 60
	return fmt.Sprintf("%02d:%02d:%02d.%03d", hours, minutes, seconds, millis)
}

// HasPendingWord reports whether any word in the segment is pending review.
func (s Segment) HasPendingWord() bool {
	for _, word := range s.Words {
		if word.Pending {
			return true
		}
	}
	return false
}

// EffectiveSpeaker returns the speaker currently shown for a segment.
func (s Segment) EffectiveSpeaker() string {
	if s.Attribution.Manual && s.Attribution.ManualSpeaker != "" {
		return s.Attribution.ManualSpeaker
	}
	return s.Attribution.SpeakerID
}

// EffectiveSpeakerName returns the display name of the current speaker.
func (s Segment) EffectiveSpeakerName() string {
	if s.Attribution.Manual && s.Attribution.ManualSpeakerName != "" {
		return s.Attribution.ManualSpeakerName
	}
	return s.Attribution.SpeakerName
}
