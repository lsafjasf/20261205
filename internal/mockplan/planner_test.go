package mockplan

import (
	"testing"
)

func TestPlanIsStoredAndAdvancedLocally(t *testing.T) {
	planner, err := NewPlanner(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	plan := &Plan{
		SessionID: "s1",
		DeviceID:  "d1",
		Steps: []PlanStep{
			{ID: "step-1", Description: "a", State: StatePending},
			{ID: "step-2", Description: "b", State: StateRunning},
		},
	}
	if err := planner.UpsertPlan(plan); err != nil {
		t.Fatal(err)
	}

	advanced, err := planner.AdvanceStep("d1", "s1", "step-1", StateCompleted)
	if err != nil {
		t.Fatal(err)
	}
	if advanced.Steps[0].State != StateCompleted || advanced.Steps[0].Attempts != 1 {
		t.Fatalf("step not advanced: %+v", advanced.Steps[0])
	}

	pending, err := planner.PendingSteps("d1", "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].ID != "step-2" {
		t.Fatalf("expected only step-2 pending, got %+v", pending)
	}
}

func TestPlanReloadsFromLocalJSON(t *testing.T) {
	dir := t.TempDir()
	planner, err := NewPlanner(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := planner.UpsertPlan(&Plan{
		SessionID: "s1", DeviceID: "d1",
		Steps: []PlanStep{{ID: "step-1", State: StatePending}},
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewPlanner(dir)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := reloaded.GetPlan("d1", "s1")
	if err != nil || plan == nil || len(plan.Steps) != 1 {
		t.Fatalf("plan not reloaded: plan=%+v err=%v", plan, err)
	}
}
