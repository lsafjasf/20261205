package service

import (
	"testing"
	"time"

	"experiment-split/internal/experiment"
	"experiment-split/internal/priority"
	"experiment-split/internal/store"
)

func newTestService(t *testing.T, overrides map[string]string) (*Service, *store.JSONStore) {
	t.Helper()
	st, err := store.NewJSONStore(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	clock := func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }
	svc := New(st, priority.NewMockResolver(overrides)).WithClock(clock)
	return svc, st
}

func seedExperiments(t *testing.T, st *store.JSONStore) {
	t.Helper()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	experiments := []experiment.Experiment{
		{ID: "e1", Name: "E1", ConflictDomain: "d1", Status: experiment.StatusRunning, Priority: 10,
			Groups: []experiment.Group{{Name: "control", Rollout: 50}, {Name: "treatment", Rollout: 50}}, StartedAt: now},
		{ID: "e2", Name: "E2", ConflictDomain: "d1", Status: experiment.StatusRunning, Priority: 20,
			Groups: []experiment.Group{{Name: "control", Rollout: 50}, {Name: "treatment", Rollout: 50}}, StartedAt: now},
		{ID: "e3", Name: "E3", ConflictDomain: "d2", Status: experiment.StatusRunning, Priority: 1,
			Groups: []experiment.Group{{Name: "on", Rollout: 100}}, StartedAt: now},
	}
	for i := range experiments {
		if err := st.UpsertExperiment(&experiments[i]); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

func findAssignment(items []experiment.Assignment, expID string) (experiment.Assignment, bool) {
	for _, item := range items {
		if item.ExperimentID == expID {
			return item, true
		}
	}
	return experiment.Assignment{}, false
}

func TestEvaluateIsStableAcrossAttributeChanges(t *testing.T) {
	svc, st := newTestService(t, nil)
	seedExperiments(t, st)

	first, err := svc.Evaluate("user-1", map[string]any{"city": "Shanghai", "age": float64(20)})
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	e3First, ok := findAssignment(first.Assignments, "e3")
	if !ok || !e3First.Active {
		t.Fatalf("missing active e3 assignment: %+v", first.Assignments)
	}

	// 属性大幅变化后重新评估：桶号、分组、分流依据必须完全一致。
	second, err := svc.Evaluate("user-1", map[string]any{"city": "Beijing", "age": float64(31), "vip": true})
	if err != nil {
		t.Fatalf("re-evaluate: %v", err)
	}
	e3Second, ok := findAssignment(second.Assignments, "e3")
	if !ok {
		t.Fatalf("e3 assignment disappeared after attribute change")
	}
	if e3Second.Bucket != e3First.Bucket || e3Second.GroupName != e3First.GroupName {
		t.Fatalf("assignment changed after attribute change: %+v vs %+v", e3First, e3Second)
	}
	if e3Second.Basis.HashInput != e3First.Basis.HashInput || e3Second.Basis.IdentityKey != "user-1" {
		t.Fatalf("hash basis not recorded correctly: %+v", e3Second.Basis)
	}

	snapshot, err := st.UserSnapshot("user-1")
	if err != nil || snapshot.Attrs["city"] != "Beijing" {
		t.Fatalf("snapshot not updated: %+v err=%v", snapshot, err)
	}
}

func TestConflictResolvedByPriorityWithNotice(t *testing.T) {
	svc, st := newTestService(t, nil)
	seedExperiments(t, st)

	result, err := svc.Evaluate("user-2", nil)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(result.Conflicts) != 1 {
		t.Fatalf("conflicts = %d, want 1: %+v", len(result.Conflicts), result.Conflicts)
	}
	notice := result.Conflicts[0]
	if notice.WinnerID != "e2" || len(notice.LoserIDs) != 1 || notice.LoserIDs[0] != "e1" {
		t.Fatalf("unexpected conflict notice: %+v", notice)
	}
	var activeCount int
	for _, item := range result.Assignments {
		if item.Active {
			activeCount++
		}
	}
	if activeCount != 2 {
		t.Fatalf("active assignments = %d, want 2 (one per conflict domain)", activeCount)
	}
}

func TestMockOverrideChangesWinnerAndReassignsHistory(t *testing.T) {
	svc, st := newTestService(t, nil)
	seedExperiments(t, st)

	first, err := svc.Evaluate("user-3", nil)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if _, ok := findAssignment(first.Assignments, "e2"); !ok {
		t.Fatal("expected e2 winner by priority")
	}

	// 新 mock 覆盖把低优先级的 e1 钉为胜者，旧 e2 归属保留但标记重分流。
	svc.resolver = priority.NewMockResolver(map[string]string{"d1": "e1"})
	second, err := svc.Evaluate("user-3", map[string]any{"x": "y"})
	if err != nil {
		t.Fatalf("re-evaluate: %v", err)
	}
	e1, ok := findAssignment(second.Assignments, "e1")
	if !ok || !e1.Active {
		t.Fatalf("e1 should become active winner: %+v", second.Assignments)
	}
	e2, ok := findAssignment(second.Assignments, "e2")
	if !ok || e2.Active || !e2.Reassigned {
		t.Fatalf("e2 history should be retained but reassigned: %+v", e2)
	}
}

func TestStopExperimentRetainsHistoryAndResult(t *testing.T) {
	svc, st := newTestService(t, nil)
	seedExperiments(t, st)

	if _, err := svc.Evaluate("user-4", map[string]any{"k": "v"}); err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	e3Before, _ := findAssignment(st.Assignments("user-4"), "e3")

	stopped, err := svc.StopExperiment("e3")
	if err != nil || stopped.Status != experiment.StatusStopped || stopped.StoppedAt.IsZero() {
		t.Fatalf("stop failed: %+v err=%v", stopped, err)
	}

	e3After, ok := findAssignment(st.Assignments("user-4"), "e3")
	if !ok {
		t.Fatal("e3 assignment deleted after stop")
	}
	if e3After.Active || !e3After.Retained {
		t.Fatalf("stopped assignment should be retained/inactive: %+v", e3After)
	}
	if e3After.Bucket != e3Before.Bucket || e3After.GroupName != e3Before.GroupName {
		t.Fatalf("historical result mutated after stop: %+v vs %+v", e3Before, e3After)
	}

	// 再次评估不复活已停止实验，历史依旧保留。
	again, err := svc.Evaluate("user-4", map[string]any{"k": "w"})
	if err != nil {
		t.Fatalf("re-evaluate after stop: %v", err)
	}
	e3Again, ok := findAssignment(again.Assignments, "e3")
	if !ok || e3Again.Active || !e3Again.Retained {
		t.Fatalf("stopped experiment resurrected: %+v", e3Again)
	}
}

func TestNewUserNotAssignedToStoppedExperiment(t *testing.T) {
	svc, st := newTestService(t, nil)
	seedExperiments(t, st)
	if _, err := svc.StopExperiment("e3"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	result, err := svc.Evaluate("brand-new-user", nil)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if _, ok := findAssignment(result.Assignments, "e3"); ok {
		t.Fatal("new user must not be assigned to a stopped experiment")
	}
}

func TestPersistenceSurvivesStoreReload(t *testing.T) {
	svc, st := newTestService(t, nil)
	seedExperiments(t, st)
	result, err := svc.Evaluate("user-9", map[string]any{"plan": "pro"})
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	dir := st.Dir()

	reloaded, err := store.NewJSONStore(dir)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	reloadedItems := reloaded.Assignments("user-9")
	if len(reloadedItems) != len(result.Assignments) {
		t.Fatalf("reloaded assignments count = %d, want %d", len(reloadedItems), len(result.Assignments))
	}
	snapshot, err := reloaded.UserSnapshot("user-9")
	if err != nil || snapshot.Attrs["plan"] != "pro" {
		t.Fatalf("reloaded snapshot wrong: %+v err=%v", snapshot, err)
	}
}
