package summary

import (
	"strings"

	"meetingnotes/internal/domain"
)

// Build derives one summary entry per segment with citations.
func Build(segments []domain.Segment, now string) []domain.SummaryEntry {
	entries := make([]domain.SummaryEntry, 0, len(segments))
	for _, segment := range segments {
		entries = append(entries, buildEntry(segment, now))
	}
	return entries
}

// RebuildFor recomputes only the summary entries backed by segmentID.
// Entries derived from unrelated segments are left untouched.
func RebuildFor(
	entries []domain.SummaryEntry,
	segments []domain.Segment,
	segmentID string,
	now string,
) ([]domain.SummaryEntry, []string, []string) {
	byID := make(map[string]domain.Segment, len(segments))
	for _, segment := range segments {
		byID[segment.ID] = segment
	}

	recomputed := make([]string, 0)
	unchanged := make([]string, 0)
	for index, entry := range entries {
		if !contains(entry.SourceSegments, segmentID) {
			unchanged = append(unchanged, entry.ID)
			continue
		}
		segment, ok := byID[segmentID]
		if !ok {
			continue
		}
		entries[index] = buildEntry(segment, now)
		recomputed = append(recomputed, entries[index].ID)
	}
	return entries, recomputed, unchanged
}

func buildEntry(segment domain.Segment, now string) domain.SummaryEntry {
	keywords := extractKeywords(segment.Text)
	speaker := segment.EffectiveSpeaker()
	headline := segment.EffectiveSpeakerName() + "：" + truncate(cleanText(segment.Text), 24)
	quote := segment.Text
	if len([]rune(quote)) > 20 {
		quote = string([]rune(quote)[:20]) + "…"
	}
	citation := domain.Citation{
		SegmentID:  segment.ID,
		SpeakerID:  speaker,
		StartMS:    segment.StartMS,
		EndMS:      segment.EndMS,
		StartClock: segment.StartClock,
		Quote:      quote,
	}
	return domain.SummaryEntry{
		ID:             "SUM-" + segment.ID,
		Headline:       headline,
		Keywords:       keywords,
		Citations:      []domain.Citation{citation},
		SourceSegments: []string{segment.ID},
		UpdatedAt:      now,
	}
}

func extractKeywords(text string) []string {
	cleaned := cleanText(text)
	if cleaned == "" {
		return nil
	}
	keywords := make([]string, 0, 3)
	seen := make(map[string]bool)
	for _, keyword := range domainLexicon {
		if !strings.Contains(cleaned, keyword) || seen[keyword] {
			continue
		}
		if containedByAny(keyword, keywords) {
			continue
		}
		seen[keyword] = true
		keywords = append(keywords, keyword)
		if len(keywords) == 3 {
			return keywords
		}
	}
	if len(keywords) == 0 {
		return fallbackKeywords(cleaned)
	}
	return keywords
}

func containedByAny(candidate string, keywords []string) bool {
	for _, keyword := range keywords {
		if strings.Contains(keyword, candidate) {
			return true
		}
	}
	return false
}

// fallbackKeywords splits unmatched text into non-overlapping two-rune words.
func fallbackKeywords(cleaned string) []string {
	runes := []rune(cleaned)
	keywords := make([]string, 0, 3)
	for index := 0; index < len(runes); index++ {
		if index+2 > len(runes) {
			break
		}
		candidate := string(runes[index : index+2])
		if fallbackStop[candidate] {
			continue
		}
		keywords = append(keywords, candidate)
		if len(keywords) == 3 {
			break
		}
	}
	return keywords
}

var fallbackStop = map[string]bool{
	"那今": true, "天的": true, "会就": true, "就到": true, "到这": true, "这里": true,
}

func cleanText(text string) string {
	for _, punctuation := range []string{"，", "。", "、", "？", "！", "：", "；"} {
		text = strings.ReplaceAll(text, punctuation, "")
	}
	return text
}

// domainLexicon is a small local vocabulary used for deterministic keyword
// extraction, ordered from most to least specific.
var domainLexicon = []string{
	"项目评审会", "测试覆盖率", "接口联调", "预算执行", "整体进度",
	"评审会", "覆盖率", "预算", "联调", "进度", "测试", "风险",
	"项目", "达标", "完成",
	"散会",
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
