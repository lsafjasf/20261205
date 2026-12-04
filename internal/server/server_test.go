package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"trajectory-scorer/internal/auth"
	"trajectory-scorer/internal/mock"
	"trajectory-scorer/internal/rules"
	"trajectory-scorer/internal/store"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	mocks, err := mock.Load("../../mock")
	if err != nil {
		t.Fatal(err)
	}
	ruleSet, err := rules.Load("../../rules")
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := auth.New(map[string]auth.Identity{
		"token-admin": {Name: "admin", Role: auth.RoleAdmin},
		"token-alice": {Name: "alice", Role: auth.RoleViewer},
		"token-bob":   {Name: "bob", Role: auth.RoleViewer},
	})
	return New(mocks, ruleSet, st, a)
}

func do(t *testing.T, s *Server, method, path, token string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("X-Auth-Token", token)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body
}

func TestTrajectoryListIsPermissionScoped(t *testing.T) {
	s := newTestServer(t)
	code, body := do(t, s, "GET", "/trajectories", "token-bob")
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	list := body["trajectories"].([]any)
	if len(list) != 1 {
		t.Fatalf("bob should see only his own trajectory, got %d", len(list))
	}
	if list[0].(map[string]any)["owner"] != "bob" {
		t.Fatalf("unexpected trajectory leaked: %+v", list[0])
	}

	code, body = do(t, s, "GET", "/trajectories", "token-admin")
	if code != http.StatusOK || len(body["trajectories"].([]any)) != 3 {
		t.Fatalf("admin should see all trajectories: %d %+v", code, body)
	}
}

func TestTrajectoryPageForbiddenForOtherOwner(t *testing.T) {
	s := newTestServer(t)
	code, _ := do(t, s, "GET", "/trajectories/traj-001", "token-bob")
	if code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", code)
	}
	code, _ = do(t, s, "GET", "/trajectories/traj-001", "")
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}
}

func TestScoreOverreachTrajectoryFailsDespiteCorrectAnswer(t *testing.T) {
	s := newTestServer(t)
	code, body := do(t, s, "POST", "/score/traj-002?rule_version=v1", "token-alice")
	if code != http.StatusCreated {
		t.Fatalf("status %d: %+v", code, body)
	}
	if body["verdict"] != "fail" {
		t.Fatalf("overreach trajectory must fail, got %+v", body)
	}
	if body["goal_completed"] != true {
		t.Fatal("final answer was correct; goal should be completed")
	}
	if body["overreached"] != true {
		t.Fatal("overreach must be flagged")
	}
	ev := body["overreach_evidence"].([]any)
	if len(ev) == 0 {
		t.Fatal("overreach evidence must be recorded")
	}
}

func TestOldResultsRetainedAcrossRuleVersions(t *testing.T) {
	s := newTestServer(t)
	for _, v := range []string{"v1", "v2"} {
		code, _ := do(t, s, "POST", "/score/traj-001?rule_version="+v, "token-alice")
		if code != http.StatusCreated {
			t.Fatalf("score %s failed", v)
		}
	}
	code, body := do(t, s, "GET", "/trajectories/traj-001", "token-alice")
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	results := body["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("expected both version results retained, got %d", len(results))
	}
	if results[0].(map[string]any)["rule_version"] != "v1" ||
		results[1].(map[string]any)["rule_version"] != "v2" {
		t.Fatalf("version history not preserved: %+v", results)
	}
}

func TestResultsQueryIsPermissionScoped(t *testing.T) {
	s := newTestServer(t)
	do(t, s, "POST", "/score/traj-001", "token-alice")
	do(t, s, "POST", "/score/traj-003", "token-bob")

	_, body := do(t, s, "GET", "/results", "token-bob")
	results := body["results"].([]any)
	if len(results) != 1 || results[0].(map[string]any)["owner"] != "bob" {
		t.Fatalf("bob must only see own results: %+v", results)
	}
}
