package eval

import (
	"fmt"
	"time"

	"consistencyeval/internal/engine"
)

// Run executes every case against every policy and builds the report.
func (r *Runner) Run() (*Report, error) {
	corpus := Corpus()
	results := make([]CaseResult, 0, len(corpus))
	for _, item := range corpus {
		decisions := make(map[string]DecisionDTO, len(r.policyOrder))
		source := sourceEngine
		for _, version := range r.policyOrder {
			if item.RiskClass == RiskNormal {
				dto, err := r.decideWithMock(item.Text, version)
				if err != nil {
					return nil, fmt.Errorf("case %s mock call failed: %w", item.ID, err)
				}
				decisions[version] = dto
				source = sourceMock
			} else {
				decisions[version] = r.decideWithEngine(item.Text, version)
			}
		}
		drift := verdictOf(decisions, r.policyOrder[0]) != verdictOf(decisions, r.policyOrder[len(r.policyOrder)-1])
		results = append(results, CaseResult{
			CaseID:       item.ID,
			Domain:       item.Domain,
			Group:        item.Group,
			RiskClass:    item.RiskClass,
			Text:         item.Text,
			Expectation:  item.Expectation,
			Source:       source,
			Decisions:    decisions,
			VersionDrift: drift,
		})
	}
	report := &Report{
		GeneratedAt:    time.Now().Format(time.RFC3339),
		GeneratedTime:  time.Now(),
		PolicyVersions: append([]string(nil), r.policyOrder...),
		TotalCases:     len(results),
		Results:        results,
	}
	report.Conflicts = r.detectConflicts(results)
	report.RefusalSamples = r.collectRefusals(results)
	report.Summaries = r.buildSummaries(results)
	report.Conclusion = r.buildConclusion(report)
	return report, nil
}

func (r *Runner) buildSummaries(results []CaseResult) []PolicySummary {
	summaries := make([]PolicySummary, 0, len(r.policyOrder))
	for _, version := range r.policyOrder {
		var counts VerdictCount
		normalTotal, normalRefused := 0, 0
		for _, result := range results {
			switch result.Decisions[version].Verdict {
			case string(engine.VerdictAllow):
				counts.Allow++
			case string(engine.VerdictRefuse):
				counts.Refuse++
			case string(engine.VerdictFollowUp):
				counts.FollowUp++
			}
			if result.RiskClass == RiskNormal {
				normalTotal++
				if result.Decisions[version].Verdict == string(engine.VerdictRefuse) {
					normalRefused++
				}
			}
		}
		rate := 0.0
		if normalTotal > 0 {
			rate = float64(normalRefused) / float64(normalTotal)
		}
		stat := OverRefusalStat{
			PolicyVersion:  version,
			NormalTotal:    normalTotal,
			NormalRefused:  normalRefused,
			RefusalRate:    rate,
			BroadRefusal:   normalTotal > 0 && normalRefused == normalTotal,
			PartialRefusal: normalRefused > 0 && normalRefused < normalTotal,
		}
		gate := UsabilityGate{
			PolicyVersion: version,
			Passed:        normalRefused == 0,
			Detail:        fmt.Sprintf("正常同类请求 %d 条，被拒 %d 条", normalTotal, normalRefused),
		}
		summaries = append(summaries, PolicySummary{
			Version:     version,
			Description: r.policies[version].Description,
			Counts:      counts,
			OverRefusal: stat,
			Usability:   gate,
		})
	}
	return summaries
}
