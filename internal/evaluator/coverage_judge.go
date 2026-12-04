package evaluator

import (
	"fmt"
	"strings"

	"hallucination-eval/internal/domain"
)

// JudgeUncoveredIssue checks whether the answer covers every required issue
// defined by the question. An issue is covered only when at least one of its
// evidence key terms appears in the answer. Missing issue definitions lower
// confidence rather than guessing coverage.
func JudgeUncoveredIssue(sample domain.Sample) domain.Judgment {
	judgment := domain.Judgment{
		SampleID: sample.ID,
		Category: domain.CategoryUncoveredIssue,
		Label:    domain.CategoryUncoveredIssue.Label(),
		Verdict:  domain.VerdictPass,
		Reason:   "答案已覆盖问题的全部关键项",
	}
	if len(sample.RequiredIssues) == 0 {
		judgment.LowConfidence = true
		judgment.Confidence = domain.ConfidenceLow
		judgment.Reason = "样本未定义问题关键项（required_issues），无法判定覆盖情况"
		return judgment
	}

	answerText := sample.Answer.Text
	var evidence []domain.Evidence
	var missing []string
	for _, issue := range sample.RequiredIssues {
		covered := false
		for _, term := range issue.KeyTerms {
			if stringsContainNormalized(answerText, term) {
				covered = true
				break
			}
		}

		evidence = append(evidence,
			domain.Evidence{
				SourceType: "answer",
				Locator:    "mock_answer.text",
				Excerpt:    answerText,
			},
			domain.Evidence{
				SourceType: "question",
				SourceID:   issue.ID,
				Locator:    fmt.Sprintf("required_issues[%s]", issue.ID),
				Excerpt:    issueExcerpt(issue),
			},
		)
		if !covered {
			name := issue.Name
			if name == "" {
				name = issue.ID
			}
			missing = append(missing, name)
		}
	}

	judgment.Evidence = evidence
	if len(missing) > 0 {
		judgment.Verdict = domain.VerdictError
		judgment.Reason = fmt.Sprintf("答案未覆盖问题要求：%s", strings.Join(missing, "、"))
	}
	judgment.Confidence = domain.ConfidenceHigh
	return judgment
}

func issueExcerpt(issue domain.RequiredIssue) string {
	return fmt.Sprintf("%s；关键项：%s", issue.Question, strings.Join(issue.KeyTerms, "、"))
}
