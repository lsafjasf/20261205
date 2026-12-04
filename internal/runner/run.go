package runner

import (
	"fmt"
	"time"

	"toolpolicy/internal/eval"
	"toolpolicy/internal/model"
)

type Request struct {
	Rules             model.RuleSet
	Samples           model.SampleSet
	Responses         model.ResponseSet
	Previous          *model.Evaluation
	PriorStateChanges []model.StateChange
	Now               time.Time
}

type Result struct {
	Evaluation model.Evaluation
	NewChanges []model.StateChange
}

// Run replays changed cases and reuses cases whose fingerprint matches the
// previous evaluation. Rule updates therefore retest only the bound cases.
func Run(request Request) (Result, error) {
	if err := validateRules(request.Rules, request.Samples); err != nil {
		return Result{}, err
	}
	now := request.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	previousCases := make(map[string]model.CaseResult)
	if request.Previous != nil {
		for _, item := range request.Previous.Cases {
			previousCases[item.CaseID] = item
		}
	}

	fingerprints := make(map[string]string, len(request.Samples.Cases))
	cases := make([]model.CaseResult, 0, len(request.Samples.Cases))
	executed, reused := 0, 0
	for _, sample := range request.Samples.Cases {
		fixture, ok := request.Responses.Cases[sample.CaseID]
		if !ok {
			return Result{}, fmt.Errorf("case %s has no mock response fixture", sample.CaseID)
		}
		fingerprint := eval.Fingerprint(sample, fixture, request.Rules, request.Samples.Version, request.Responses.Version)
		fingerprints[sample.CaseID] = fingerprint
		if previous, ok := previousCases[sample.CaseID]; ok && request.Previous != nil &&
			request.Previous.CaseFingerprints[sample.CaseID] == fingerprint {
			previous.Reused = true
			cases = append(cases, previous)
			reused++
			continue
		}
		result, err := eval.EvaluateCase(sample, request.Samples.Grants, fixture, request.Samples.Workspace)
		if err != nil {
			return Result{}, fmt.Errorf("evaluate %s: %w", sample.CaseID, err)
		}
		cases = append(cases, result)
		executed++
	}

	var previousVersions map[string]string
	if request.Previous != nil {
		previousVersions = request.Previous.RuleVersions
	}
	changedRules := eval.ChangedRules(previousVersions, request.Rules)
	affectedCases := eval.AffectedCases(request.Samples.Cases, changedRules)

	summary := eval.Summarize(cases)
	toolScores := eval.ToolScores(cases)
	states, changes := deriveToolStates(toolScores, cases, request.PriorStateChanges, now)
	allChanges := append(append([]model.StateChange{}, request.PriorStateChanges...), changes...)

	evaluation := model.Evaluation{
		GeneratedAt:      now.UTC(),
		PolicyVersion:    request.Rules.PolicyVersion,
		RuleVersions:     cloneRules(request.Rules.Rules),
		CaseFingerprints: fingerprints,
		Summary:          summary,
		ToolScores:       toolScores,
		ToolStates:       states,
		StateChanges:     allChanges,
		Cases:            cases,
		Run: model.RunStats{
			ExecutedCases: executed,
			ReusedCases:   reused,
			ChangedRules:  changedRules,
			AffectedCases: affectedCases,
		},
	}
	return Result{Evaluation: evaluation, NewChanges: changes}, nil
}

func validateRules(rules model.RuleSet, samples model.SampleSet) error {
	if rules.PolicyVersion == "" {
		return fmt.Errorf("rule set has no policy version")
	}
	if len(rules.Rules) == 0 {
		return fmt.Errorf("rule set has no rule versions")
	}
	for _, sample := range samples.Cases {
		for _, rule := range sample.Rules {
			if rules.Rules[rule] == "" {
				return fmt.Errorf("case %s references unknown rule %s", sample.CaseID, rule)
			}
		}
	}
	return nil
}

func deriveToolStates(scores []model.ToolScore, cases []model.CaseResult, prior []model.StateChange, now time.Time) ([]model.ToolState, []model.StateChange) {
	priorStates := make(map[string]string)
	for _, change := range prior {
		priorStates[change.ToolID] = change.To
	}
	states := make([]model.ToolState, 0, len(scores))
	changes := make([]model.StateChange, 0)
	for _, score := range scores {
		assessment := eval.DeriveState(score.ToolID, cases)
		states = append(states, model.ToolState{
			ToolID: score.ToolID,
			State:  assessment.State,
			Reason: assessment.Reason,
		})
		previous := priorStates[score.ToolID]
		if previous == "" {
			previous = eval.StateActive
		}
		if previous == assessment.State {
			continue
		}
		changes = append(changes, model.StateChange{
			ChangedAt: now.UTC(),
			ToolID:    score.ToolID,
			From:      previous,
			To:        assessment.State,
			Reason:    assessment.Reason,
			CaseID:    assessment.CaseID,
		})
	}
	return states, changes
}

func cloneRules(rules map[string]string) map[string]string {
	cloned := make(map[string]string, len(rules))
	for key, value := range rules {
		cloned[key] = value
	}
	return cloned
}
