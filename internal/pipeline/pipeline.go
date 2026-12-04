package pipeline

import (
	"fmt"

	"meetingnotes/internal/domain"
	"meetingnotes/internal/mockdata"
)

// BuildSegments runs the local mock ASR + diarization data through the
// alignment pipeline and produces display-ready transcript segments.
func BuildSegments() []domain.Segment {
	turns := mockdata.TranscriptTurns()
	diarization := mockdata.Diarization()
	decisions := make(map[string]domain.SpeakerAttribution, len(diarization))
	for _, decision := range diarization {
		decisions[decision.TurnID] = evaluate(decision)
	}

	segments := make([]domain.Segment, 0, len(turns))
	for index, turn := range turns {
		words := make([]domain.Word, len(turn.Words))
		lowConfidence := false
		for wordIndex, sourceWord := range turn.Words {
			word := sourceWord
			word.Pending = word.Confidence < domain.WordConfidenceFloor
			if word.Pending {
				lowConfidence = true
			}
			words[wordIndex] = word
		}
		attribution := decisions[turn.TurnID]
		segment := domain.Segment{
			ID:            fmt.Sprintf("RAW%d", index+1),
			StartMS:       words[0].StartMS,
			EndMS:         words[len(words)-1].EndMS,
			StartClock:    domain.Clock(words[0].StartMS),
			EndClock:      domain.Clock(words[len(words)-1].EndMS),
			Words:         words,
			Text:          domain.JoinText(words),
			Attribution:   attribution,
			LowConfidence: lowConfidence,
			MergedFrom:    []string{fmt.Sprintf("RAW%d", index+1)},
			SourceTurns:   []string{turn.TurnID},
		}
		segment.Status = computeStatus(segment)
		segments = append(segments, segment)
	}
	return mergeAdjacent(segments)
}

// evaluate turns mock diarization candidates into an attribution decision.
func evaluate(decision mockdata.MockDiarization) domain.SpeakerAttribution {
	candidates := append([]domain.SpeakerCandidate(nil), decision.Candidates...)
	top := candidates[0]
	conflict := false
	if len(candidates) > 1 {
		gap := top.Score - candidates[1].Score
		conflict = top.Score < domain.AttributionFloor || gap < domain.AttributionConflictGap
	}
	return domain.SpeakerAttribution{
		SpeakerID:       top.SpeakerID,
		SpeakerName:     top.SpeakerName,
		Confidence:      top.Score,
		Candidates:      candidates,
		Conflict:        conflict,
		OriginalSpeaker: top.SpeakerID,
	}
}

// mergeAdjacent merges consecutive clean segments of the same speaker.
// A segment containing pending words or a speaker conflict is never merged,
// so low-confidence content cannot silently move into another speaker block.
func mergeAdjacent(segments []domain.Segment) []domain.Segment {
	if len(segments) < 2 {
		return segments
	}
	result := make([]domain.Segment, 0, len(segments))
	current := segments[0]
	for _, next := range segments[1:] {
		if canMerge(current, next) {
			current = mergeTwo(current, next)
			continue
		}
		result = append(result, current)
		current = next
	}
	result = append(result, current)

	renumbered := make([]domain.Segment, len(result))
	for index, segment := range result {
		segment.ID = fmt.Sprintf("SEG%d", index+1)
		renumbered[index] = segment
	}
	return renumbered
}

func canMerge(left, right domain.Segment) bool {
	if left.LowConfidence || right.LowConfidence {
		return false
	}
	if left.Attribution.Conflict || right.Attribution.Conflict {
		return false
	}
	if left.Attribution.Manual || right.Attribution.Manual {
		return false
	}
	return left.Attribution.SpeakerID == right.Attribution.SpeakerID
}

func mergeTwo(left, right domain.Segment) domain.Segment {
	mergedFrom := append(append([]string(nil), left.MergedFrom...), right.MergedFrom...)
	sourceTurns := append(append([]string(nil), left.SourceTurns...), right.SourceTurns...)
	words := append(append([]domain.Word(nil), left.Words...), right.Words...)
	merged := domain.Segment{
		ID:            left.ID,
		StartMS:       left.StartMS,
		EndMS:         right.EndMS,
		StartClock:    domain.Clock(left.StartMS),
		EndClock:      domain.Clock(right.EndMS),
		Words:         words,
		Text:          domain.JoinText(words),
		Attribution:   left.Attribution,
		LowConfidence: false,
		MergedFrom:    mergedFrom,
		SourceTurns:   sourceTurns,
	}
	merged.Status = computeStatus(merged)
	return merged
}

func computeStatus(segment domain.Segment) string {
	switch {
	case segment.LowConfidence && segment.Attribution.Conflict:
		return domain.StatusBoth
	case segment.LowConfidence:
		return domain.StatusLowConf
	case segment.Attribution.Conflict:
		return domain.StatusConflict
	default:
		return domain.StatusOK
	}
}
