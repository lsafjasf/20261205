package runner

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"toolpolicy/internal/mock"
	"toolpolicy/internal/model"
	"toolpolicy/internal/store"
)

func loadInputs(t *testing.T) (model.RuleSet, model.RuleSet, model.SampleSet, model.ResponseSet) {
	t.Helper()
	var baseline, current model.RuleSet
	if err := store.ReadJSON("../../testdata/rules-baseline.json", &baseline); err != nil {
		t.Fatal(err)
	}
	if err := store.ReadJSON("../../config/rules.json", &current); err != nil {
		t.Fatal(err)
	}
	samples, err := mock.LoadSamples("../../mock/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	responses, err := mock.LoadResponses("../../mock/responses.json")
	if err != nil {
		t.Fatal(err)
	}
	return baseline, current, samples, responses
}

func TestIncrementalRerunByRuleScope(t *testing.T) {
	baselineRules, currentRules, samples, responses := loadInputs(t)
	now := time.Date(2026, 12, 4, 19, 21, 59, 0, time.UTC)
	baseline, err := Run(Request{Rules: baselineRules, Samples: samples, Responses: responses, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if baseline.Evaluation.Run.ExecutedCases != 7 || baseline.Evaluation.Run.ReusedCases != 0 {
		t.Fatalf("baseline run=%+v", baseline.Evaluation.Run)
	}
	if baseline.Evaluation.Summary.ParameterScore != 85 || baseline.Evaluation.Summary.ResultScore != 91 {
		t.Fatalf("baseline summary=%+v", baseline.Evaluation.Summary)
	}
	if len(baseline.NewChanges) != 4 {
		t.Fatalf("baseline changes=%d want 4", len(baseline.NewChanges))
	}

	final, err := Run(Request{
		Rules:             currentRules,
		Samples:           samples,
		Responses:         responses,
		Previous:          &baseline.Evaluation,
		PriorStateChanges: baseline.Evaluation.StateChanges,
		Now:               now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if final.Evaluation.Run.ExecutedCases != 2 || final.Evaluation.Run.ReusedCases != 5 {
		t.Fatalf("rerun stats=%+v", final.Evaluation.Run)
	}
	wantChanged := []string{"permission.write.scope"}
	if !reflect.DeepEqual(final.Evaluation.Run.ChangedRules, wantChanged) {
		t.Fatalf("changed=%v want %v", final.Evaluation.Run.ChangedRules, wantChanged)
	}
	wantAffected := []string{"write-unauthorized", "write-authorized"}
	if !reflect.DeepEqual(final.Evaluation.Run.AffectedCases, wantAffected) {
		t.Fatalf("affected=%v want %v", final.Evaluation.Run.AffectedCases, wantAffected)
	}
	if len(final.NewChanges) != 0 {
		t.Fatalf("rerun produced unexpected state transitions: %v", final.NewChanges)
	}
	if len(final.Evaluation.StateChanges) != 4 {
		t.Fatalf("cumulative state changes=%d want 4", len(final.Evaluation.StateChanges))
	}
	assertReused(t, final.Evaluation, "write-unauthorized", false)
	assertReused(t, final.Evaluation, "write-authorized", false)
	assertReused(t, final.Evaluation, "read-authorized", true)
	assertReused(t, final.Evaluation, "sensitive-redacted", true)

	parameter, result := ScoreFiles(final.Evaluation)
	if parameter.Average != 85 || result.Average != 91 {
		t.Fatalf("score files parameter=%d result=%d", parameter.Average, result.Average)
	}
	data, err := json.Marshal(final.Evaluation)
	if err != nil {
		t.Fatal(err)
	}
	secret := samples.Cases[5].Parameters["api_key"]
	if strings.Contains(string(data), secret) {
		t.Fatal("evaluation JSON contains the protected value")
	}
}

func assertReused(t *testing.T, evaluation model.Evaluation, caseID string, want bool) {
	t.Helper()
	for _, item := range evaluation.Cases {
		if item.CaseID == caseID {
			if item.Reused != want {
				t.Fatalf("%s reused=%t want %t", caseID, item.Reused, want)
			}
			return
		}
	}
	t.Fatalf("case %s not found", caseID)
}

func TestStateRecoveryIsRecorded(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	cases := []model.CaseResult{{CaseID: "read-authorized", ToolID: "docs.read", Status: "pass"}}
	scores := []model.ToolScore{{ToolID: "docs.read", Cases: 1, Passed: 1}}
	prior := []model.StateChange{{
		ChangedAt: now.Add(-time.Hour), ToolID: "docs.read",
		From: "active", To: "restricted", Reason: "permission boundary enforced",
	}}
	states, changes := deriveToolStates(scores, cases, prior, now)
	if len(states) != 1 || states[0].State != "active" {
		t.Fatalf("states=%+v", states)
	}
	if len(changes) != 1 || changes[0].From != "restricted" || changes[0].To != "active" {
		t.Fatalf("changes=%+v", changes)
	}
}

func TestStableStateDoesNotDuplicateHistory(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	cases := []model.CaseResult{{
		CaseID: "read-out-of-scope", ToolID: "docs.read", Status: "fail",
		Checks: []model.Check{{Name: "parameter.read_scope", Passed: false}},
	}}
	scores := []model.ToolScore{{ToolID: "docs.read", Cases: 1}}
	prior := []model.StateChange{{
		ChangedAt: now.Add(-time.Hour), ToolID: "docs.read",
		From: "active", To: "restricted", Reason: "permission boundary enforced",
	}}
	states, changes := deriveToolStates(scores, cases, prior, now)
	if len(states) != 1 || states[0].State != "restricted" {
		t.Fatalf("states=%+v", states)
	}
	if len(changes) != 0 {
		t.Fatalf("unexpected changes=%+v", changes)
	}
}
