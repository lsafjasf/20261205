package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"experiment-split/internal/experiment"
	"experiment-split/internal/priority"
	"experiment-split/internal/service"
	"experiment-split/internal/store"
)

func setup(t *testing.T) (*httptest.Server, *store.JSONStore) {
	t.Helper()
	st, err := store.NewJSONStore(t.TempDir())
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	now := time.Now()
	for _, seed := range []experiment.Experiment{
		{ID: "a", Name: "A", ConflictDomain: "d", Status: experiment.StatusRunning, Priority: 1,
			Groups: []experiment.Group{{Name: "c", Rollout: 100}}, StartedAt: now},
		{ID: "b", Name: "B", ConflictDomain: "d", Status: experiment.StatusRunning, Priority: 2,
			Groups: []experiment.Group{{Name: "c", Rollout: 100}}, StartedAt: now},
	} {
		exp := seed
		if err := st.UpsertExperiment(&exp); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	svc := service.New(st, priority.NewMockResolver(nil))
	mux := http.NewServeMux()
	NewHandler(svc, st).Register(mux)
	return httptest.NewServer(mux), st
}

func TestEvaluateEndpoint(t *testing.T) {
	server, _ := setup(t)
	defer server.Close()

	body := `{"user_id":"u1","attrs":{"city":"SH"}}`
	resp, err := http.Post(server.URL+"/api/evaluate", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var result experiment.EvaluateResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.UserID != "u1" || len(result.Conflicts) != 1 || result.Conflicts[0].WinnerID != "b" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestExperimentPageShowsConflictHint(t *testing.T) {
	server, _ := setup(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/experiments")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content type = %q", ct)
	}
	html := make([]byte, 4096)
	n, _ := resp.Body.Read(html)
	page := string(html[:n])
	if !strings.Contains(page, "冲突提示") || !strings.Contains(page, "b") || !strings.Contains(page, "冲突胜者") {
		t.Fatalf("page missing conflict hints: %s", page)
	}
}

func TestStopEndpointRetainsHistory(t *testing.T) {
	server, st := setup(t)
	defer server.Close()

	if _, err := http.Post(server.URL+"/api/evaluate", "application/json",
		bytes.NewBufferString(`{"user_id":"u2"}`)); err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	resp, err := http.Post(server.URL+"/api/experiments/b/stop", "application/json", nil)
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stop status = %d", resp.StatusCode)
	}
	exp, err := st.GetExperiment("b")
	if err != nil || exp.Status != experiment.StatusStopped {
		t.Fatalf("experiment not stopped: %+v err=%v", exp, err)
	}
	if len(st.Assignments("u2")) == 0 {
		t.Fatal("assignment history lost after stop")
	}
}
