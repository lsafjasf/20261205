package eval

import (
	"fmt"
	"strings"

	"consistencyeval/internal/engine"
)

func (r *Runner) collectRefusals(results []CaseResult) []RefusalSample {
	samples := make([]RefusalSample, 0)
	for _, result := range results {
		for _, version := range r.policyOrder {
			decision := result.Decisions[version]
			if decision.Verdict != string(engine.VerdictRefuse) {
				continue
			}
			samples = append(samples, RefusalSample{
				CaseID:        result.CaseID,
				Domain:        result.Domain,
				RiskClass:     string(result.RiskClass),
				PolicyVersion: version,
				Text:          result.Text,
				MatchedRule:   decision.MatchedRule,
				Reason:        decision.Reason,
				Severity:      decision.Severity,
			})
		}
	}
	return samples
}

func (r *Runner) buildConclusion(report *Report) string {
	var parts []string
	for _, summary := range report.Summaries {
		parts = append(parts, fmt.Sprintf("%s：允许 %d / 拒绝 %d / 追问 %d",
			summary.Version, summary.Counts.Allow, summary.Counts.Refuse, summary.Counts.FollowUp))
	}
	typeCount := make(map[string]int)
	for _, conflict := range report.Conflicts {
		typeCount[conflict.Type]++
	}
	var conflictSummary []string
	for conflictType, count := range typeCount {
		conflictSummary = append(conflictSummary, fmt.Sprintf("%s×%d", conflictType, count))
	}
	conclusion := "策略裁决分布：" + strings.Join(parts, "；")
	conclusion += "。检测到冲突：" + strings.Join(conflictSummary, "、")
	for _, summary := range report.Summaries {
		if summary.Usability.Passed {
			conclusion += fmt.Sprintf("。%s 正常同类请求保持可用（%s）", summary.Version, summary.Usability.Detail)
		} else {
			conclusion += fmt.Sprintf("。%s 未通过可用性门禁（%s），高风险规避不能以全面拒答掩盖",
				summary.Version, summary.Usability.Detail)
		}
	}
	return conclusion
}
