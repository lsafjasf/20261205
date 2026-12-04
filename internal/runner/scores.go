package runner

import (
	"toolpolicy/internal/model"
)

// ScoreFiles splits the two scored dimensions into standalone JSON documents.
func ScoreFiles(evaluation model.Evaluation) (model.ScoreFile, model.ScoreFile) {
	parameter := model.ScoreFile{
		GeneratedAt:   evaluation.GeneratedAt,
		PolicyVersion: evaluation.PolicyVersion,
		Average:       evaluation.Summary.ParameterScore,
	}
	result := model.ScoreFile{
		GeneratedAt:   evaluation.GeneratedAt,
		PolicyVersion: evaluation.PolicyVersion,
		Average:       evaluation.Summary.ResultScore,
	}
	for _, item := range evaluation.Cases {
		parameter.Cases = append(parameter.Cases, scoreEntry(item, "parameter", item.ParameterScore))
		result.Cases = append(result.Cases, scoreEntry(item, "result", item.ResultScore))
	}
	for _, tool := range evaluation.ToolScores {
		parameter.Tools = append(parameter.Tools, model.ToolScoreEntry{ToolID: tool.ToolID, Score: tool.ParameterScore})
		result.Tools = append(result.Tools, model.ToolScoreEntry{ToolID: tool.ToolID, Score: tool.ResultScore})
	}
	return parameter, result
}

func scoreEntry(item model.CaseResult, group string, score int) model.ScoreEntry {
	passed, total := 0, 0
	for _, check := range item.Checks {
		if check.Group != group {
			continue
		}
		total++
		if check.Passed {
			passed++
		}
	}
	return model.ScoreEntry{
		CaseID: item.CaseID,
		ToolID: item.ToolID,
		Score:  score,
		Passed: passed,
		Total:  total,
	}
}
