package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"crossdevicesync/internal/mockplan"
	"crossdevicesync/internal/session"
	"crossdevicesync/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	planner, err := mockplan.NewPlanner(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(st, planner).Handler()), st
}

func doJSON(t *testing.T, method, url, device string, body any) (map[string]any, int) {
	t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if device != "" {
		req.Header.Set("X-Device-Id", device)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return out, resp.StatusCode
}

func sampleSession() map[string]any {
	return map[string]any{
		"id":           "s1",
		"modelVersion": "v1",
		"messages": []map[string]any{{
			"id":   "m1",
			"role": "user",
			"paragraphs": []map[string]any{
				{"id": "p1", "text": "base", "updatedAt": time.Now().UTC()},
			},
			"updatedAt": time.Now().UTC(),
		}},
		"toolSteps": []map[string]any{
			{"id": "t1", "tool": "shell", "status": "running", "updatedAt": time.Now().UTC()},
		},
		"attachments": []map[string]any{
			{"id": "a1", "name": "f", "storageUri": "u1", "updatedAt": time.Now().UTC()},
		},
	}
}

func TestHTTPSyncProducesReadableConflictAndResolves(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	out, status := doJSON(t, http.MethodPost, ts.URL+"/sessions", "d-old", sampleSession())
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body=%v", status, out)
	}

	localEdit := func(text string) map[string]any {
		sess := sampleSession()
		sess["messages"].([]map[string]any)[0]["paragraphs"].([]map[string]any)[0]["text"] = text
		return sess
	}

	oldBody := map[string]any{"baseRevision": 1, "local": localEdit("old edit")}
	if _, status = doJSON(t, http.MethodPost, ts.URL+"/sessions/s1/sync", "d-old", oldBody); status != http.StatusOK {
		t.Fatalf("old sync status = %d", status)
	}

	newBody := map[string]any{"baseRevision": 1, "local": localEdit("new edit")}
	syncOut, status := doJSON(t, http.MethodPost, ts.URL+"/sessions/s1/sync", "d-new", newBody)
	if status != http.StatusOK {
		t.Fatalf("new sync status = %d", status)
	}
	if has, _ := syncOut["hasConflicts"].(bool); !has {
		t.Fatalf("expected conflicts in sync response: %v", syncOut)
	}

	// The conflict page must be human-readable HTML.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/sessions/s1/conflicts", nil)
	req.Header.Set("Accept", "text/html")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body := bytes.NewBuffer(nil)
	bodyBytes, _ := io.ReadAll(resp.Body)
	body.Write(bodyBytes)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(body.String(), "会话冲突页") {
		t.Fatalf("conflict page not readable: status=%d body=%s", resp.StatusCode, body.String())
	}

	conflicts, _ := doJSON(t, http.MethodGet, ts.URL+"/sessions/s1/conflicts", "", nil)
	list := conflicts["conflicts"].([]any)
	conflictID := list[0].(map[string]any)["id"].(string)

	resolveBody := map[string]string{"resolution": "remote"}
	if _, status = doJSON(t, http.MethodPost, ts.URL+"/sessions/s1/conflicts/"+conflictID+"/resolve", "d-new", resolveBody); status != http.StatusOK {
		t.Fatalf("resolve status = %d", status)
	}

	sess, status := doJSON(t, http.MethodGet, ts.URL+"/sessions/s1", "", nil)
	if status != http.StatusOK {
		t.Fatalf("get session status = %d", status)
	}
	paragraphs := sess["messages"].([]any)[0].(map[string]any)["paragraphs"].([]any)
	if paragraphs[0].(map[string]any)["text"] != "old edit" {
		t.Fatalf("remote resolution was not applied: %v", paragraphs[0])
	}
}

func TestHTTPRejectsSyncWithoutDeviceHeader(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	_, status := doJSON(t, http.MethodPost, ts.URL+"/sessions", "d-old", sampleSession())
	if status != http.StatusCreated {
		t.Fatalf("create status = %d", status)
	}
	body := map[string]any{"baseRevision": 1, "local": sampleSession()}
	out, status := doJSON(t, http.MethodPost, ts.URL+"/sessions/s1/sync", "", body)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 without device header, got %d: %v", status, out)
	}
}

func TestHTTPDeviceEndpointExposesLogAndLastSync(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	if _, status := doJSON(t, http.MethodPost, ts.URL+"/sessions", "d-old", sampleSession()); status != http.StatusCreated {
		t.Fatalf("create status = %d", status)
	}
	device, status := doJSON(t, http.MethodGet, ts.URL+"/devices/d-old", "", nil)
	if status != http.StatusOK {
		t.Fatalf("device status = %d", status)
	}
	if device["lastSyncAt"] == nil {
		t.Fatalf("last sync time missing: %v", device)
	}
	if len(device["operations"].([]any)) == 0 {
		t.Fatalf("operation log missing: %v", device)
	}
}

func TestSyncRequestDoesNotCarryPlanField(t *testing.T) {
	raw, err := json.Marshal(SyncRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "plan") || strings.Contains(string(raw), "Plan") {
		t.Fatalf("sync payload must not include model plan: %s", string(raw))
	}
	_ = session.Conflict{}
}
