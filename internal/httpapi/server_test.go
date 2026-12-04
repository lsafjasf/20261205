package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"audit-export/internal/audit"
	"audit-export/internal/delete"
	"audit-export/internal/export"
	"audit-export/internal/httpapi"
	"audit-export/internal/mask"
	"audit-export/internal/mockdata"
	"audit-export/internal/policy"
	"audit-export/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(mockdata.SeedEvents()); err != nil {
		t.Fatal(err)
	}
	ledger, err := export.OpenLedger(dir)
	if err != nil {
		t.Fatal(err)
	}
	creator := export.NewCreator(dir, st, mask.New(mask.DefaultPolicy()), ledger)
	creator.Provider = mockdata.LocalProvider{}
	deleter := delete.New(st, policy.DefaultDeletionConfig())
	rbac := policy.NewRBAC(policy.DefaultRBACConfig())
	srv := httpapi.New(httpapi.Deps{
		Store: st, Masker: mask.New(mask.DefaultPolicy()),
		Exporter: creator, Deleter: deleter, RBAC: rbac,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, st
}

func doJSON(t *testing.T, method, url, role, token string, body any) (int, map[string]any, string) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if role != "" {
		req.Header.Set("X-Audit-Role", role)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return resp.StatusCode, decoded, string(raw)
}

func TestHealthIsPublic(t *testing.T) {
	ts, _ := newTestServer(t)
	status, body, _ := doJSON(t, http.MethodGet, ts.URL+"/healthz", "", "", nil)
	if status != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health status=%d body=%v", status, body)
	}
}

func TestRBACGuardsChainAndExport(t *testing.T) {
	ts, _ := newTestServer(t)

	status, _, _ := doJSON(t, http.MethodGet, ts.URL+"/api/chains", "", "", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous chains status = %d want 401", status)
	}

	status, body, raw := doJSON(t, http.MethodGet, ts.URL+"/api/chains", "viewer", "", nil)
	if status != http.StatusOK {
		t.Fatalf("viewer chains status = %d body=%s", status, raw)
	}
	chains, _ := body["chains"].([]any)
	if len(chains) != 4 {
		t.Fatalf("viewer should see 4 chains, got %d", len(chains))
	}
	if !strings.Contains(raw, "chain-req-1002") {
		t.Fatal("chain response missing anomalous chain")
	}

	status, _, _ = doJSON(t, http.MethodPost, ts.URL+"/api/exports", "viewer", "",
		map[string]any{"mode": "full"})
	if status != http.StatusForbidden {
		t.Fatalf("viewer export status = %d want 403", status)
	}

	status, body, raw = doJSON(t, http.MethodPost, ts.URL+"/api/exports", "", "demo-token-auditor",
		map[string]any{"mode": "full"})
	if status != http.StatusCreated {
		t.Fatalf("auditor export status = %d raw=%s", status, raw)
	}
	receipt, _ := body["receipt"].(map[string]any)
	if receipt["export_id"] != "export-v1" || receipt["version"].(float64) != 1 {
		t.Fatalf("unexpected receipt: %v", receipt)
	}
}

func TestIncrementalExportOverHTTP(t *testing.T) {
	ts, st := newTestServer(t)
	status, body, raw := doJSON(t, http.MethodPost, ts.URL+"/api/exports", "auditor", "",
		map[string]any{"mode": "full"})
	if status != http.StatusCreated {
		t.Fatalf("v1 export failed: %s", raw)
	}
	r1 := body["receipt"].(map[string]any)

	for i, ev := range []audit.Event{
		{EventID: "evt-http-new-1", TraceID: "chain-http-new", Kind: audit.KindModel,
			Status: "ok", Payload: map[string]any{"model": "m", "prompt": "new question"}},
		{EventID: "evt-http-new-2", TraceID: "chain-http-new", Kind: audit.KindTool,
			Status: "ok", Payload: map[string]any{"tool": "calc", "http_status": 200}},
	} {
		if _, err := st.Append(ev); err != nil {
			t.Fatal(err)
		}
		_ = i
	}

	status, body, raw = doJSON(t, http.MethodPost, ts.URL+"/api/exports", "auditor", "",
		map[string]any{"mode": "incremental", "base_export_id": r1["export_id"]})
	if status != http.StatusCreated {
		t.Fatalf("incremental export failed: %s", raw)
	}
	r2 := body["receipt"].(map[string]any)
	rangeMap := r2["range"].(map[string]any)
	if rangeMap["after_seq"].(float64) != 17 || rangeMap["through_seq"].(float64) != 19 ||
		rangeMap["event_count"].(float64) != 2 {
		t.Fatalf("incremental range wrong: %+v", rangeMap)
	}

	status, _, raw = doJSON(t, http.MethodGet, ts.URL+"/api/receipts/export-v2", "viewer", "", nil)
	if status != http.StatusOK || !strings.Contains(raw, "chain-http-new") {
		t.Fatalf("receipt fetch status=%d raw=%s", status, raw)
	}
}

func TestDeletionAllowlistOverHTTP(t *testing.T) {
	ts, _ := newTestServer(t)

	status, _, _ := doJSON(t, http.MethodPost, ts.URL+"/api/deletions", "viewer", "",
		map[string]any{
			"target": map[string]string{"type": "chain", "id": "chain-req-1004"},
			"fields": []string{"actor.email"},
		})
	if status != http.StatusForbidden {
		t.Fatalf("viewer deletion status = %d want 403", status)
	}

	status, body, raw := doJSON(t, http.MethodPost, ts.URL+"/api/deletions", "admin", "",
		map[string]any{
			"target": map[string]string{"type": "chain", "id": "chain-req-1002"},
			"fields": []string{"payload.prompt", "payload.api_key", "event_id"},
			"reason": "test rejection",
		})
	if status != http.StatusBadRequest {
		t.Fatalf("rejected deletion status = %d raw=%s", status, raw)
	}
	if body["error"] != "fields_rejected" {
		t.Fatalf("unexpected error body: %v", body)
	}

	status, _, raw = doJSON(t, http.MethodPost, ts.URL+"/api/deletions", "admin", "",
		map[string]any{
			"target": map[string]string{"type": "chain", "id": "chain-req-1004"},
			"fields": []string{"payload.prompt", "actor.email"},
			"reason": "test allowed deletion",
		})
	if status != http.StatusOK {
		t.Fatalf("allowed deletion status = %d raw=%s", status, raw)
	}

	status, body, _ = doJSON(t, http.MethodGet, ts.URL+"/api/events?trace_id=chain-req-1004", "viewer", "", nil)
	if status != http.StatusOK {
		t.Fatalf("get chain events status=%d", status)
	}
	events, _ := body["events"].([]any)
	for _, e := range events {
		ev := e.(map[string]any)
		if actor, ok := ev["actor"].(map[string]any); ok {
			if _, exists := actor["email"]; exists {
				t.Fatalf("email should be removed from API event: %v", actor)
			}
		}
		if payload, ok := ev["payload"].(map[string]any); ok {
			if _, exists := payload["prompt"]; exists {
				t.Fatalf("prompt should be removed from API event: %v", payload)
			}
		}
	}
}

func TestPermissionedAuditReceiptPage(t *testing.T) {
	ts, _ := newTestServer(t)
	status, _, raw := doJSON(t, http.MethodPost, ts.URL+"/api/exports", "admin", "",
		map[string]any{"mode": "full"})
	if status != http.StatusCreated {
		t.Fatalf("export failed: %s", raw)
	}

	resp, err := http.Get(ts.URL + "/receipts/export-v1")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("receipt page without auth status = %d want 401", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/receipts/export-v1", nil)
	req.Header.Set("X-Audit-Role", "viewer")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	htmlRaw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("viewer receipt page status = %d", resp.StatusCode)
	}
	page := string(htmlRaw)
	for _, want := range []string{"chain-req-1002", "ANOM-001", "导出增量范围", "sha256:", "审计导出回执"} {
		if !strings.Contains(page, want) {
			t.Errorf("receipt page missing %q", want)
		}
	}
	if strings.Contains(page, "{{") {
		t.Error("receipt page contains unrendered template markers")
	}

	req403, _ := http.NewRequest(http.MethodGet, ts.URL+"/audit", nil)
	req403.Header.Set("X-Audit-Role", "nobody")
	resp403, err := http.DefaultClient.Do(req403)
	if err != nil {
		t.Fatal(err)
	}
	resp403.Body.Close()
	if resp403.StatusCode != http.StatusForbidden {
		t.Fatalf("overview with unknown role status = %d want 403", resp403.StatusCode)
	}

	reqOK, _ := http.NewRequest(http.MethodGet, ts.URL+"/audit", nil)
	reqOK.Header.Set("X-Audit-Role", "viewer")
	respOK, err := http.DefaultClient.Do(reqOK)
	if err != nil {
		t.Fatal(err)
	}
	overview, _ := io.ReadAll(respOK.Body)
	respOK.Body.Close()
	if respOK.StatusCode != http.StatusOK || !strings.Contains(string(overview), "操作审计总览") {
		t.Fatalf("overview page wrong status=%d", respOK.StatusCode)
	}
}

func TestMockHTTPClientFetchesSamples(t *testing.T) {
	mockServer := httptest.NewServer(mockdata.NewMockServer())
	defer mockServer.Close()
	client := mockdata.NewHTTPClient(mockServer.URL)
	samples, err := client.AnomalySamples(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 3 || samples[0].SampleID != "ANOM-001" || samples[0].Source != "local-mock" {
		t.Fatalf("mock samples wrong: %+v", samples)
	}
}
