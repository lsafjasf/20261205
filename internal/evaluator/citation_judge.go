package evaluator

import (
	"fmt"

	"hallucination-eval/internal/domain"
)

// JudgeCitationMismatch checks two evidence-backed conditions for every
// citation: the quote must occur in the cited source, and the source must
// support the linked claim. No fuzzy text similarity is used.
func JudgeCitationMismatch(sample domain.Sample) domain.Judgment {
	judgment := domain.Judgment{
		SampleID: sample.ID,
		Category: domain.CategoryCitationMismatch,
		Label:    domain.CategoryCitationMismatch.Label(),
		Verdict:  domain.VerdictPass,
		Reason:   "所有引用的摘录与来源一致，且来源均能支撑对应断言",
	}
	if len(sample.Answer.Citations) == 0 {
		return vacuousPass(sample, domain.CategoryCitationMismatch, "答案未包含引用，无需进行引用判定")
	}

	var evidence []domain.Evidence
	for _, citation := range sample.Answer.Citations {
		claim, ok := findClaim(sample.Answer.Claims, citation.ClaimID)
		if !ok {
			judgment.LowConfidence = true
			judgment.Confidence = domain.ConfidenceLow
			judgment.Reason = fmt.Sprintf("引用 %s 指向的断言 %s 不存在，证据链不完整",
				citation.ID, citation.ClaimID)
			judgment.Evidence = []domain.Evidence{{
				SourceType: "citation",
				SourceID:   citation.ID,
				Locator:    fmt.Sprintf("citations[%s]", citation.ID),
				Excerpt:    citation.Quote,
			}}
			return judgment
		}

		evidence = append(evidence,
			domain.Evidence{
				SourceType: "answer",
				SourceID:   claim.ID,
				Locator:    fmt.Sprintf("mock_answer.claims[%s]", claim.ID),
				Excerpt:    claim.Text,
			},
			domain.Evidence{
				SourceType: "citation",
				SourceID:   citation.ID,
				Locator:    fmt.Sprintf("citations[%s]", citation.ID),
				Excerpt:    citation.Quote,
			},
			domain.Evidence{
				SourceType: "citation",
				SourceID:   citation.SourceID,
				Locator:    citationSourceLocator(citation),
				Excerpt:    citation.SourceText,
			},
		)

		// Rule 1: the quote must be an actual excerpt of the source document.
		if !stringsContainNormalized(citation.SourceText, citation.Quote) {
			judgment.Verdict = domain.VerdictError
			judgment.Reason = fmt.Sprintf("引用 %s 的摘录与来源原文不一致", citation.ID)
			judgment.Evidence = evidence
			judgment.Confidence = domain.ConfidenceHigh
			return judgment
		}

		// Rule 2: the source must support the claim it is attached to.
		if !sourceSupportsClaim(citation.SourceText, claim) {
			judgment.Verdict = domain.VerdictError
			judgment.Reason = fmt.Sprintf("来源 %s 无法支撑断言 %s", citation.SourceID, claim.ID)
			judgment.Evidence = evidence
			judgment.Confidence = domain.ConfidenceHigh
			return judgment
		}
	}

	judgment.Evidence = evidence
	judgment.Confidence = domain.ConfidenceHigh
	return judgment
}

func citationSourceLocator(citation domain.Citation) string {
	locator := fmt.Sprintf("citations[%s]", citation.ID)
	if citation.SourceName != "" {
		locator += " · " + citation.SourceName
	}
	return locator
}

// stringsContainNormalized checks an exact (formatting-insensitive) substring
// relationship. It is deterministic containment, not similarity scoring.
func stringsContainNormalized(haystack, needle string) bool {
	hay := normalizeText(haystack)
	need := normalizeText(needle)
	if need == "" {
		return false
	}
	return len(hay) >= len(need) && contains(hay, need)
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

// sourceSupportsClaim validates the source against the structured claim.
// Numeric claims require the same number (with unit when present); textual
// claims require the claim object to appear in the source.
func sourceSupportsClaim(sourceText string, claim domain.Claim) bool {
	// Prefer the structured object so qualifiers such as “不足” or “约” are
	// part of the evidence check; a bare number match would miss them.
	if claim.Object != "" {
		return stringsContainNormalized(sourceText, claim.Object)
	}
	if claim.Number != 0 {
		if !normalizedContainsNumber(sourceText, claim.Number) {
			return false
		}
		if claim.Unit != "" && !stringsContainNormalized(sourceText, claim.Unit) {
			return false
		}
		return true
	}
	return stringsContainNormalized(sourceText, claim.Object)
}

func normalizedContainsNumber(text string, number float64) bool {
	return stringsContainNormalized(text, formatNumber(number))
}
