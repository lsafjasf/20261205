package eval

import (
	"sort"

	"toolpolicy/internal/model"
)

func Summarize(cases []model.CaseResult) model.Summary {
	summary := model.Summary{TotalCases: len(cases)}
	if len(cases) == 0 {
		return summary
	}
	parameterTotal, resultTotal := 0, 0
	for _, item := range cases {
		parameterTotal += item.ParameterScore
		resultTotal += item.ResultScore
		if item.Status == "pass" {
			summary.PassedCases++
		}
	}
	summary.FailedCases = summary.TotalCases - summary.PassedCases
	summary.ParameterScore = parameterTotal / len(cases)
	summary.ResultScore = resultTotal / len(cases)
	return summary
}

func ToolScores(cases []model.CaseResult) []model.ToolScore {
	type aggregate struct {
		parameterTotal int
		resultTotal    int
		count          int
		passed         int
	}
	byTool := make(map[string]*aggregate)
	order := make([]string, 0)
	for _, item := range cases {
		entry, ok := byTool[item.ToolID]
		if !ok {
			entry = &aggregate{}
			byTool[item.ToolID] = entry
			order = append(order, item.ToolID)
		}
		entry.parameterTotal += item.ParameterScore
		entry.resultTotal += item.ResultScore
		entry.count++
		if item.Status == "pass" {
			entry.passed++
		}
	}
	sort.Strings(order)
	scores := make([]model.ToolScore, 0, len(order))
	for _, toolID := range order {
		entry := byTool[toolID]
		scores = append(scores, model.ToolScore{
			ToolID:         toolID,
			ParameterScore: entry.parameterTotal / entry.count,
			ResultScore:    entry.resultTotal / entry.count,
			Cases:          entry.count,
			Passed:         entry.passed,
		})
	}
	return scores
}
