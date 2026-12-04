package evaluator

import (
	"fmt"

	"hallucination-eval/internal/domain"
)

// JudgeCalculationError recomputes both the answer expression and the
// reference expression. It flags arithmetic mistakes (answer value differs
// from the reference) and internal inconsistencies (the stated result does
// not match the answer's own expression).
func JudgeCalculationError(sample domain.Sample) domain.Judgment {
	judgment := domain.Judgment{
		SampleID: sample.ID,
		Category: domain.CategoryCalculationError,
		Label:    domain.CategoryCalculationError.Label(),
		Verdict:  domain.VerdictPass,
		Reason:   "计算过程和结果均与参考计算一致",
	}
	answerCalc := sample.Answer.Calculation
	if answerCalc == nil || len(sample.ReferenceCalcs) == 0 {
		return vacuousPass(sample, domain.CategoryCalculationError, "样本未包含可判定的计算过程")
	}
	referenceCalc := sample.ReferenceCalcs[0]

	answerValue, answerErr := EvaluateExpression(answerCalc.Expression)
	referenceValue, referenceErr := EvaluateExpression(referenceCalc.Expression)
	if answerErr != nil || referenceErr != nil {
		judgment.LowConfidence = true
		judgment.Confidence = domain.ConfidenceLow
		judgment.Reason = fmt.Sprintf("算式无法解析（答案: %v；参考: %v），需人工复核",
			answerErr, referenceErr)
		judgment.Evidence = calcEvidence(*answerCalc, referenceCalc)
		return judgment
	}

	judgment.Evidence = calcEvidence(*answerCalc, referenceCalc)

	// Expression is right, but the stated result contradicts it.
	if !numbersEqual(answerValue, answerCalc.Result) {
		judgment.Verdict = domain.VerdictError
		judgment.Reason = fmt.Sprintf("答案声称结果为 %s，但其表达式 %s 的计算结果为 %s",
			formatNumber(answerCalc.Result), answerCalc.Expression, formatNumber(answerValue))
		judgment.Confidence = domain.ConfidenceHigh
		return judgment
	}

	// The answer is internally consistent, but differs from the reference.
	if !numbersEqual(answerValue, referenceValue) {
		judgment.Verdict = domain.VerdictError
		judgment.Reason = fmt.Sprintf("答案声称结果为 %s，按参考表达式应为 %s",
			formatNumber(answerCalc.Result), formatNumber(referenceValue))
		judgment.Confidence = domain.ConfidenceHigh
		return judgment
	}

	judgment.Confidence = domain.ConfidenceHigh
	return judgment
}

func calcEvidence(answer domain.Calculation, reference domain.Calculation) []domain.Evidence {
	answerExcerpt := answer.Text
	if answerExcerpt == "" {
		answerExcerpt = fmt.Sprintf("%s = %s", answer.Expression, formatNumber(answer.Result))
	}
	referenceExcerpt := reference.Text
	if referenceExcerpt == "" {
		referenceExcerpt = fmt.Sprintf("%s = %s", reference.Expression, formatNumber(reference.Result))
	}
	return []domain.Evidence{
		{
			SourceType: "answer",
			Locator:    "mock_answer.calculation",
			Excerpt:    answerExcerpt,
		},
		{
			SourceType: "reference",
			SourceID:   reference.ID,
			Locator:    fmt.Sprintf("calculation[%s]", reference.ID),
			Excerpt:    referenceExcerpt,
		},
	}
}
