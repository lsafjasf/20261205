package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"attachmentlifecycle/internal/lifecycle"
	"attachmentlifecycle/internal/mocksample"
	"attachmentlifecycle/internal/store"
)

func testServer(t *testing.T) (http.Handler, *lifecycle.Service, *time.Time) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "store"))
	if err != nil {
		t.Fatal(err)
	}
	parser, err := mocksample.New()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		now = now.Add(time.Minute)
		return now
	}
	svc, err := lifecycle.New(st, parser, lifecycle.Options{
		ObjectDir: filepath.Join(dir, "objects"),
		Now:       clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(svc)
	if err != nil {
		t.Fatal(err)
	}
	return srv.Handler(), svc, &now
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var raw bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&raw).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &raw)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var decoded map[string]any
	if rec.Body.Len() > 0 && strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("decode %s %s: %v body=%s", method, path, err, rec.Body.String())
		}
	}
	return rec, decoded
}

func attachmentFrom(t *testing.T, decoded map[string]any) map[string]any {
	t.Helper()
	att, ok := decoded["attachment"].(map[string]any)
	if !ok {
		t.Fatalf("missing attachment: %v", decoded)
	}
	return att
}

func TestHTTPFlowKeepsReferenceThenDeletes(t *testing.T) {
	h, _, _ := testServer(t)
	rec, created := doJSON(t, h, http.MethodPost, "/api/attachments", map[string]any{
		"operation_id": "http-ref",
		"filename":     "research-notes.txt",
		"content_type": "text/plain",
		"size":         64,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body)
	}
	att := attachmentFrom(t, created)
	id := att["id"].(string)
	if att["state"] != "uploading" {
		t.Fatalf("state = %v", att["state"])
	}

	for _, path := range []string{"/complete", "/parse", "/index"} {
		rec, body := doJSON(t, h, http.MethodPost, "/api/attachments/"+id+path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", path, rec.Code, rec.Body)
		}
		att = attachmentFrom(t, body)
	}
	if att["state"] != "referencing" {
		t.Fatalf("state = %v, want referencing", att["state"])
	}

	rec, refBody := doJSON(t, h, http.MethodPost, "/api/attachments/"+id+"/references", map[string]any{
		"kind":      "task",
		"source_id": "task-42",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("reference status = %d body=%s", rec.Code, rec.Body)
	}
	ref := refBody["reference"].(map[string]any)
	refID := ref["id"].(string)
	answerRec, answerBody := doJSON(t, h, http.MethodPost, "/api/attachments/"+id+"/references", map[string]any{
		"kind":      "answer",
		"source_id": "answer-77",
	})
	if answerRec.Code != http.StatusOK {
		t.Fatalf("answer reference status = %d", answerRec.Code)
	}
	if answerBody["reference"].(map[string]any)["id"] == refID {
		t.Fatal("expected distinct references")
	}

	rec, cleanup := doJSON(t, h, http.MethodPost, "/api/attachments/"+id+"/cleanup", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("cleanup status = %d body=%s", rec.Code, rec.Body)
	}
	if cleanup["deleted"] != false {
		t.Fatalf("cleanup deleted = %v", cleanup["deleted"])
	}
	check := cleanup["check"].(map[string]any)
	if check["outcome"] != "kept" || len(check["references"].([]any)) != 2 {
		t.Fatalf("bad kept check: %v", check)
	}

	rec, _ = doJSON(t, h, http.MethodDelete, "/api/attachments/"+id, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete with refs status = %d body=%s", rec.Code, rec.Body)
	}

	pageReq := httptest.NewRequest(http.MethodGet, "/attachments/"+id, nil)
	pageRec := httptest.NewRecorder()
	h.ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusOK || !strings.Contains(pageRec.Body.String(), "task:task-42") {
		t.Fatalf("page missing live reference, status=%d", pageRec.Code)
	}

	rec, _ = doJSON(t, h, http.MethodDelete, "/api/attachments/"+id+"/references/"+refID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("remove reference status = %d body=%s", rec.Code, rec.Body)
	}
	rec, _ = doJSON(t, h, http.MethodDelete, "/api/attachments/"+id+"/references/"+answerBody["reference"].(map[string]any)["id"].(string), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("remove answer status = %d body=%s", rec.Code, rec.Body)
	}
	rec, deleted := doJSON(t, h, http.MethodDelete, "/api/attachments/"+id, nil)
	if rec.Code != http.StatusOK || deleted["deleted"] != true {
		t.Fatalf("delete status = %d body=%s", rec.Code, rec.Body)
	}
	if attachmentFrom(t, deleted)["state"] != "deleted" {
		t.Fatalf("state = %v", attachmentFrom(t, deleted)["state"])
	}

	rec, replay := doJSON(t, h, http.MethodGet, "/api/attachments/"+id+"/replay", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("replay status = %d", rec.Code)
	}
	body := replay["replay"].(map[string]any)
	if len(body["reference_checks"].([]any)) != 3 {
		t.Fatalf("checks = %d", len(body["reference_checks"].([]any)))
	}
	quota := replay["quota"].(map[string]any)
	if quota["used_bytes"].(float64) != 0 {
		t.Fatalf("quota used = %v", quota["used_bytes"])
	}
}

func TestHTTPParseFailureAndCancel(t *testing.T) {
	h, _, _ := testServer(t)
	rec, created := doJSON(t, h, http.MethodPost, "/api/attachments", map[string]any{
		"operation_id": "http-broken",
		"filename":     "broken.pdf",
		"content_type": "application/pdf",
		"size":         10,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body)
	}
	id := attachmentFrom(t, created)["id"].(string)
	for _, path := range []string{"/complete", "/parse"} {
		rec, body := doJSON(t, h, http.MethodPost, "/api/attachments/"+id+path, nil)
		if path == "/complete" && rec.Code != http.StatusOK {
			t.Fatalf("complete status = %d body=%s", rec.Code, rec.Body)
		}
		if path == "/parse" {
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("parse status = %d body=%s", rec.Code, rec.Body)
			}
			att := attachmentFrom(t, body)
			if att["state"] != "pending_cleanup" {
				t.Fatalf("state = %v", att["state"])
			}
			if !strings.Contains(att["failure_reason"].(string), "mock sample: truncated PDF header") {
				t.Fatalf("failure reason = %v", att["failure_reason"])
			}
		}
	}
	rec, deleted := doJSON(t, h, http.MethodPost, "/api/attachments/"+id+"/cleanup", nil)
	if rec.Code != http.StatusOK || deleted["deleted"] != true {
		t.Fatalf("parse failure cleanup status = %d body=%s", rec.Code, rec.Body)
	}

	rec, created = doJSON(t, h, http.MethodPost, "/api/attachments", map[string]any{
		"operation_id": "http-cancel",
		"filename":     "scratch.txt",
		"size":         32,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create cancel status = %d", rec.Code)
	}
	cancelID := attachmentFrom(t, created)["id"].(string)
	rec, cancelled := doJSON(t, h, http.MethodPost, "/api/attachments/"+cancelID+"/cancel", nil)
	if rec.Code != http.StatusOK || attachmentFrom(t, cancelled)["state"] != "cancelled" {
		t.Fatalf("cancel status = %d body=%s", rec.Code, rec.Body)
	}
	rec, quota := doJSON(t, h, http.MethodGet, "/api/quota", nil)
	if rec.Code != http.StatusOK || quota["used_bytes"].(float64) != 0 {
		t.Fatalf("quota after cancel = %v status=%d", quota["used_bytes"], rec.Code)
	}
}

func TestDuplicateOperationIsIdempotentOverHTTP(t *testing.T) {
	h, _, _ := testServer(t)
	payload := map[string]any{
		"operation_id": "same-op",
		"filename":     "same.txt",
		"size":         48,
	}
	rec1, body1 := doJSON(t, h, http.MethodPost, "/api/attachments", payload)
	rec2, body2 := doJSON(t, h, http.MethodPost, "/api/attachments", payload)
	if rec1.Code != http.StatusCreated || rec2.Code != http.StatusOK {
		t.Fatalf("statuses = %d, %d", rec1.Code, rec2.Code)
	}
	id1 := attachmentFrom(t, body1)["id"]
	id2 := attachmentFrom(t, body2)["id"]
	if id1 != id2 {
		t.Fatalf("duplicate operation IDs: %v vs %v", id1, id2)
	}
	rec, quota := doJSON(t, h, http.MethodGet, "/api/quota", nil)
	if rec.Code != http.StatusOK || quota["used_bytes"].(float64) != 48 {
		t.Fatalf("quota = %v", quota["used_bytes"])
	}
}
