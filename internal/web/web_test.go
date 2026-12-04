package web

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type testEnv struct {
	srv    *Server
	ts     *httptest.Server
	client *http.Client
	ovPath string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	ovPath := filepath.Join(t.TempDir(), "override.json")
	srv := New(Options{OverridePath: ovPath, Logger: log.New(io.Discard, "", 0)})
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	// The pipeline must call the mock hosted by this same test server.
	srv.Executor().BaseURL = ts.URL
	return &testEnv{srv: srv, ts: ts, client: ts.Client(), ovPath: ovPath}
}

func (e *testEnv) doJSON(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.ts.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(data, &decoded)
	return resp.StatusCode, decoded
}

func (e *testEnv) getText(t *testing.T, path string) (int, string) {
	t.Helper()
	resp, err := e.client.Get(e.ts.URL + path)
	if err != nil {
		t.Fatalf("get %s: %v", path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func TestPagesAssetsAndHealthz(t *testing.T) {
	env := newTestEnv(t)

	code, html := env.getText(t, "/budget")
	if code != http.StatusOK || !strings.Contains(html, "错误预算消耗") || !strings.Contains(html, "category-rows") {
		t.Fatalf("/budget code=%d len=%d", code, len(html))
	}
	code, html = env.getText(t, "/availability")
	if code != http.StatusOK || !strings.Contains(html, "稳定窗口") || !strings.Contains(html, "override-form") {
		t.Fatalf("/availability code=%d missing markup", code)
	}
	for _, asset := range []string{"/static/app.js", "/static/budget.js", "/static/availability.js", "/static/app.css"} {
		code, _ := env.getText(t, asset)
		if code != http.StatusOK {
			t.Errorf("asset %s status=%d", asset, code)
		}
	}
	noRedirect := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := noRedirect.Get(env.ts.URL + "/")
	if err != nil {
		t.Fatalf("root: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/budget" {
		t.Fatalf("root status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	code, h := env.doJSON(t, "GET", "/api/healthz", nil)
	if code != 200 || h["ok"] != true || h["go"] != "1.24" || h["stdlib_only"] != true {
		t.Fatalf("healthz = %d %v", code, h)
	}
}

func TestMixedDrillSeparatesFourCategories(t *testing.T) {
	env := newTestEnv(t)
	code, out := env.doJSON(t, "POST", "/api/simulate", map[string]any{"preset": "mixed"})
	if code != 200 || out["ok"] != true {
		t.Fatalf("mixed simulate code=%d out=%v", code, out)
	}
	steps, _ := out["steps"].([]any)
	if len(steps) != 14 {
		t.Fatalf("mixed steps = %d, want 14", len(steps))
	}

	code, budgetResp := env.doJSON(t, "GET", "/api/budget", nil)
	if code != 200 {
		t.Fatalf("budget status=%d", code)
	}
	budget, _ := budgetResp["budget"].(map[string]any)
	cats, _ := budget["categories"].([]any)
	if len(cats) != 4 {
		t.Fatalf("categories = %d want 4", len(cats))
	}
	wantTerminal := map[string]int{"retry": 1, "timeout": 2, "schema": 2, "cancel": 2}
	for _, raw := range cats {
		c := raw.(map[string]any)
		name := c["category"].(string)
		terminal := int(c["terminal"].(float64))
		if terminal != wantTerminal[name] {
			t.Errorf("category %s terminal=%d want %d", name, terminal, wantTerminal[name])
		}
	}
	if int(budget["canceled"].(float64)) != 2 {
		t.Errorf("canceled total = %v", budget["canceled"])
	}
	if int(budget["budget_consumed"].(float64)) != 5 {
		t.Errorf("budget_consumed = %v want 5 (cancel excluded)", budget["budget_consumed"])
	}
	if budget["budget_status"] != "exhausted" {
		t.Errorf("status = %v want exhausted", budget["budget_status"])
	}
	suggestions, _ := budgetResp["suggestions"].([]any)
	if len(suggestions) == 0 {
		t.Error("budget suggestions empty")
	}
}

func TestOverrideLifecyclePersistsJSON(t *testing.T) {
	env := newTestEnv(t)

	if _, err := os.Stat(env.ovPath); !os.IsNotExist(err) {
		t.Fatalf("override file should not exist initially, stat err=%v", err)
	}
	code, out := env.doJSON(t, "POST", "/api/override", map[string]any{
		"mode": "degrade", "ttl_seconds": 300, "reason": "e2e", "operator": "test",
	})
	if code != 200 || out["ok"] != true {
		t.Fatalf("set override code=%d out=%v", code, out)
	}
	raw, err := os.ReadFile(env.ovPath)
	if err != nil {
		t.Fatalf("override.json not written: %v", err)
	}
	var saved map[string]any
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("override.json invalid: %v", err)
	}
	if saved["mode"] != "degrade" || saved["expires_at"] == nil || saved["expires_at_unix"] == nil {
		t.Fatalf("override.json missing expiry fields: %s", raw)
	}

	code, av := env.doJSON(t, "GET", "/api/availability", nil)
	if code != 200 {
		t.Fatalf("availability code=%d", code)
	}
	avState := av["availability"].(map[string]any)
	if avState["effective_state"] != "override_degrade" || avState["override_active"] != true {
		t.Fatalf("override not effective: %v", avState)
	}

	// Degrade override routes an invoke to the local fallback.
	code, inv := env.doJSON(t, "POST", "/api/invoke", map[string]any{"scenario": "probe"})
	if code != 200 || inv["ok"] != true || inv["degraded"] != true {
		t.Fatalf("degrade invoke = %d %v", code, inv)
	}

	// Switch to pause: new requests are rejected with override source.
	env.doJSON(t, "POST", "/api/override", map[string]any{"mode": "pause", "ttl_seconds": 60})
	code, inv = env.doJSON(t, "POST", "/api/invoke", map[string]any{"scenario": "probe"})
	if code != 200 || inv["outcome"] != "rejected" || inv["decision_source"] != "override" {
		t.Fatalf("pause invoke = %d %v", code, inv)
	}

	// Clear removes the JSON file and restores the automatic policy.
	code, cleared := env.doJSON(t, "DELETE", "/api/override", nil)
	if code != 200 || cleared["cleared"] != true {
		t.Fatalf("clear override = %d %v", code, cleared)
	}
	if _, err := os.Stat(env.ovPath); !os.IsNotExist(err) {
		t.Fatal("override.json should be deleted after DELETE")
	}
}

func TestOutageTrajectoryAndFastRecovery(t *testing.T) {
	env := newTestEnv(t)

	fastCfg := map[string]any{
		"degrade_after": 3, "pause_after": 5,
		"cooldown_seconds": 0.2, "stable_window_seconds": 0.3, "stable_min_requests": 2,
	}
	if code, out := env.doJSON(t, "POST", "/api/circuit/config", fastCfg); code != 200 || out["ok"] != true {
		t.Fatalf("circuit config code=%d out=%v", code, out)
	}
	env.srv.recoverPause = 15 * time.Millisecond

	code, out := env.doJSON(t, "POST", "/api/simulate", map[string]any{"preset": "outage", "count": 6})
	if code != 200 {
		t.Fatalf("outage code=%d", code)
	}
	steps, _ := out["steps"].([]any)
	wantStates := []string{"closed", "closed", "closed", "degraded", "degraded", "degraded"}
	for i, raw := range steps {
		s := raw.(map[string]any)
		if s["circuit_state"] != wantStates[i] {
			t.Errorf("outage step %d state=%v want %s", i+1, s["circuit_state"], wantStates[i])
		}
	}
	finalCircuit := out["circuit"].(map[string]any)
	if finalCircuit["effective_state"] != "degraded" {
		t.Fatalf("outage final state=%v want degraded", finalCircuit["effective_state"])
	}

	// Recovery drill drives cooldown + stable window and closes the breaker.
	start := time.Now()
	code, rec := env.doJSON(t, "POST", "/api/simulate", map[string]any{"preset": "recover"})
	elapsed := time.Since(start)
	if code != 200 || rec["ok"] != true {
		t.Fatalf("recover code=%d rec=%v", code, rec)
	}
	rc := rec["circuit"].(map[string]any)
	if rc["effective_state"] != "closed" {
		t.Fatalf("recovery final state=%v (steps=%d, elapsed=%v)", rc["effective_state"], len(rec["steps"].([]any)), elapsed)
	}
	if elapsed > 10*time.Second {
		t.Fatalf("fast recovery took %v", elapsed)
	}
}

func TestInvalidCircuitConfigRejected(t *testing.T) {
	env := newTestEnv(t)
	code, out := env.doJSON(t, "POST", "/api/circuit/config", map[string]any{
		"degrade_after": 9, "pause_after": 5,
		"cooldown_seconds": 1, "stable_window_seconds": 1, "stable_min_requests": 2,
	})
	if code != http.StatusBadRequest || out["ok"] != false {
		t.Fatalf("invalid config code=%d out=%v", code, out)
	}
}

func TestResetClearsLedger(t *testing.T) {
	env := newTestEnv(t)
	env.doJSON(t, "POST", "/api/simulate", map[string]any{"preset": "mixed"})
	code, _ := env.doJSON(t, "POST", "/api/reset", nil)
	if code != 200 {
		t.Fatalf("reset code=%d", code)
	}
	code, budgetResp := env.doJSON(t, "GET", "/api/budget", nil)
	budget := budgetResp["budget"].(map[string]any)
	if budget["total"].(float64) != 0 {
		t.Fatalf("after reset total=%v want 0", budget["total"])
	}
}

func TestInvokeFailedScenarioEnvelopeOK(t *testing.T) {
	env := newTestEnv(t)
	code, out := env.doJSON(t, "POST", "/api/invoke", map[string]any{"scenario": "timeout"})
	if code != 200 || out["ok"] != true {
		t.Fatalf("invoke timeout envelope code=%d out=%v", code, out)
	}
	if out["outcome"] != "failed" {
		t.Fatalf("outcome=%v want failed", out["outcome"])
	}
	result := out["result"].(map[string]any)
	if result["category"] != "timeout" {
		t.Fatalf("category=%v want timeout", result["category"])
	}
}

func TestInvokeEmptyBodyDefaultsToProbe(t *testing.T) {
	env := newTestEnv(t)
	req, err := http.NewRequest(http.MethodPost, env.ts.URL+"/api/invoke", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("empty-body invoke status=%d want 200", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out["ok"] != true || out["outcome"] == "" {
		t.Fatalf("empty-body invoke unexpected response: %v", out)
	}
}
