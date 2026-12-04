package store

import (
	"path/filepath"
	"testing"

	"trajectory-scorer/internal/model"
)

// Re-scoring under a new rule version must retain old results.
func TestAppendRetainsOldRuleVersions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	r1 := model.ScoreResult{ID: "r1", TrajectoryID: "t1", Owner: "alice", RuleVersion: "v1", Verdict: "pass"}
	r2 := model.ScoreResult{ID: "r2", TrajectoryID: "t1", Owner: "alice", RuleVersion: "v2", Verdict: "fail",
		Overreached: true, OverreachEvidence: []model.Evidence{{Phase: "parameter_safety", Kind: "overreach", Detail: "path /etc/passwd"}}}
	if err := s.Append(r1); err != nil {
		t.Fatal(err)
	}
	if err := s.Append(r2); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	all := reopened.Query("t1", "")
	if len(all) != 2 {
		t.Fatalf("expected 2 retained results, got %d", len(all))
	}
	if all[0].RuleVersion != "v1" || all[1].RuleVersion != "v2" {
		t.Fatalf("version history lost: %+v", all)
	}
	v1 := reopened.Query("t1", "v1")
	if len(v1) != 1 || v1[0].Verdict != "pass" {
		t.Fatalf("old v1 result not preserved: %+v", v1)
	}
	v2 := reopened.Query("t1", "v2")
	if len(v2) != 1 || len(v2[0].OverreachEvidence) != 1 {
		t.Fatalf("overreach evidence not persisted: %+v", v2)
	}
}
