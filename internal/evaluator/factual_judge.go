package evaluator

import (
	"fmt"

	"hallucination-eval/internal/domain"
)

// JudgeFactualError verifies every atomic claim against its reference fact.
// Numeric evidence is compared numerically with units; textual evidence is
// compared after normalization. Missing evidence lowers confidence instead of
// producing an unsupported "error" verdict.
func JudgeFactualError(sample domain.Sample) domain.Judgment {
	judgment := domain.Judgment{
		SampleID: sample.ID,
		Category: domain.CategoryFactualError,
		Label:    domain.CategoryFactualError.Label(),
		Verdict:  domain.VerdictPass,
		Reason:   genericPassReason,
	}
	if len(sample.ReferenceFacts) == 0 {
		return vacuousPass(sample, domain.CategoryFactualError, genericPassReason)
	}

	var evidence []domain.Evidence
	for _, fact := range sample.ReferenceFacts {
		claim, ok := findClaim(sample.Answer.Claims, fact.ClaimID)
		if !ok {
			// No answer claim means this fact cannot be judged at all.
			judgment.LowConfidence = true
			judgment.Confidence = domain.ConfidenceLow
			judgment.Reason = fmt.Sprintf("缺少与参考事实 %s 对应的答案断言，无法完成事实判定", fact.ID)
			evidence = append(evidence, domain.Evidence{
				SourceType: "reference",
				SourceID:   fact.ID,
				Locator:    referenceFactLocator(fact),
				Excerpt:    fact.Text,
			})
			judgment.Evidence = evidence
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
				SourceType: "reference",
				SourceID:   fact.ID,
				Locator:    referenceFactLocator(fact),
				Excerpt:    fact.Text,
			},
		)

		if mismatch, reason := factMismatch(claim, fact); mismatch {
			judgment.Verdict = domain.VerdictError
			judgment.Reason = reason
			judgment.Evidence = evidence
			judgment.Confidence = domain.ConfidenceHigh
			return judgment
		}
	}

	judgment.Evidence = evidence
	judgment.Confidence = domain.ConfidenceHigh
	return judgment
}

func referenceFactLocator(fact domain.Fact) string {
	locator := fmt.Sprintf("reference_facts[%s]", fact.ID)
	if fact.Source != "" {
		locator += " · " + fact.Source
	}
	return locator
}

func factMismatch(claim domain.Claim, fact domain.Fact) (bool, string) {
	// Numeric facts: compare the measured value numerically, then check units.
	if fact.Number != 0 || claim.Number != 0 {
		if !numbersEqual(claim.Number, fact.Number) {
			return true, fmt.Sprintf("断言 %s 的客体为“%s”，参考事实为“%s”",
				claim.ID, claim.Object, fact.Expected)
		}
		if fact.Unit != "" && claim.Unit != "" &&
			normalizeText(fact.Unit) != normalizeText(claim.Unit) {
			return true, fmt.Sprintf("断言 %s 的单位为“%s”，参考事实要求“%s”",
				claim.ID, claim.Unit, fact.Unit)
		}
		return false, ""
	}
	if normalizeText(claim.Object) != normalizeText(fact.Expected) {
		return true, fmt.Sprintf("断言 %s 的客体为“%s”，参考事实为“%s”",
			claim.ID, claim.Object, fact.Expected)
	}
	return false, ""
}
