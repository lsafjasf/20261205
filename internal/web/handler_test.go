package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"promptmatrix/internal/mock"
	"promptmatrix/internal/service"
	"promptmatrix/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, *service.Service) {
	t.Helper()
	st, _, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(st, mock.NewFromMap(nil))
	if err := svc.SeedIfEmpty(); err != nil {
		t.Fatal(err)
	}
	return New(svc), svc
}

func do(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v\nbody=%s", path, err, rec.Body.String())
		}
	}
	return rec.Code, out
}

func TestMatrixPageAndAPIFlow(t *testing.T) {
	h, _ := newTestServer(t)

	// Static page is served.
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}

	code, body := do(t, h, "GET", "/api/matrix", nil)
	if code != http.StatusOK || body["matrix"] == nil {
		t.Fatalf("GET /api/matrix failed: %d %v", code, body)
	}

	code, body = do(t, h, "POST", "/api/run", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("run failed: %d %v", code, body)
	}
	summary := body["summary"].(map[string]any)
	if len(summary["ran"].([]any)) != 8 {
		t.Fatalf("expected 8 runs, got %v", summary["ran"])
	}

	// Confirm one combo, then batch run must skip it.
	key := "formal|fr|pro-b"
	if code, _ = do(t, h, "POST", "/api/results/confirm",
		map[string]string{"key": key, "note": "ok"}); code != http.StatusOK {
		t.Fatalf("confirm failed: %d", code)
	}
	_, body = do(t, h, "POST", "/api/run", map[string]any{})
	summary = body["summary"].(map[string]any)
	skipped := summary["skippedConfirmed"].([]any)
	if len(skipped) != 1 || skipped[0] != key {
		t.Fatalf("confirmed combo must be skipped, got %v", skipped)
	}

	// Audit endpoint exposes the confirmation event.
	code, body = do(t, h, "GET", "/api/audit", nil)
	if code != http.StatusOK {
		t.Fatalf("audit failed: %d", code)
	}
	sawConfirm := false
	for _, ev := range body["events"].([]any) {
		if ev.(map[string]any)["action"] == "manual_confirm" {
			sawConfirm = true
		}
	}
	if !sawConfirm {
		t.Fatal("audit endpoint must list manual_confirm events")
	}
}

func TestAPIRunBlockedOnMissingVariable(t *testing.T) {
	h, svc := newTestServer(t)
	m, _, _ := svc.Snapshot()
	delete(m.Inputs[0].Variables, "tone")
	if code, _ := do(t, h, "PUT", "/api/matrix", map[string]any{
		"template":  m.Template,
		"inputs":    m.Inputs,
		"languages": m.Languages,
		"models":    m.Models,
	}); code != http.StatusOK {
		t.Fatalf("matrix update failed: %d", code)
	}
	code, body := do(t, h, "POST", "/api/run", map[string]any{})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d", code)
	}
	if body["summary"] == nil {
		t.Fatal("blocked run must still return its check summary")
	}
}
