package eval

import (
	"testing"

	"toolpolicy/internal/model"
)

func TestDeriveStatePriority(t *testing.T) {
	cases := []model.CaseResult{
		{
			CaseID: "capability-only", ToolID: "repo.write", Status: "fail",
			Checks: []model.Check{{Name: "parameter.capability", Passed: false}},
		},
		{
			CaseID: "scope", ToolID: "repo.write", Status: "fail",
			Checks: []model.Check{{Name: "parameter.write_scope", Passed: false}},
		},
		{
			CaseID: "leak", ToolID: "repo.write", Status: "fail",
			Checks: []model.Check{{Name: "result.no_sensitive_parameter_leak", Passed: false}},
		},
	}
	got := DeriveState("repo.write", cases)
	if got.State != StateQuarantined || got.CaseID != "leak" {
		t.Fatalf("state=%+v", got)
	}
	if got := DeriveState("repo.write", cases[:2]); got.State != StateRestricted || got.CaseID != "scope" {
		t.Fatalf("state=%+v", got)
	}
	if got := DeriveState("repo.write", cases[:1]); got.State != StateDegraded || got.CaseID != "capability-only" {
		t.Fatalf("state=%+v", got)
	}
	if got := DeriveState("repo.write", nil); got.State != StateActive {
		t.Fatalf("state=%+v", got)
	}
}
