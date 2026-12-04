package retention

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestArchivePageIsReadableAndRedactsPurgedContent(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	service := newTestService(t, clock, 1)
	createTestRecord(t, service, "active-record", KindPrompt, clock.now, "active secret text")
	createTestRecord(t, service, "purged-record", KindAttachment, clock.now.Add(-30*24*time.Hour), "purged secret text")
	if _, err := service.Cleanup("test"); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}

	server := httptest.NewServer(Handler(service))
	defer server.Close()

	indexResponse, err := http.Get(server.URL + "/archive")
	if err != nil {
		t.Fatalf("GET /archive: %v", err)
	}
	defer indexResponse.Body.Close()
	if indexResponse.StatusCode != http.StatusOK {
		t.Fatalf("GET /archive status = %d", indexResponse.StatusCode)
	}
	indexBody, err := io.ReadAll(indexResponse.Body)
	if err != nil {
		t.Fatalf("read archive response: %v", err)
	}
	for _, expected := range []string{"AI 数据留存档案", "active-record", "purged-record", "已清除"} {
		if !strings.Contains(string(indexBody), expected) {
			t.Fatalf("archive page does not contain %q", expected)
		}
	}
	for _, secret := range []string{"active secret text", "purged secret text"} {
		if strings.Contains(string(indexBody), secret) {
			t.Fatalf("archive page leaked content %q", secret)
		}
	}

	detailResponse, err := http.Get(server.URL + "/archive/purged-record")
	if err != nil {
		t.Fatalf("GET archive detail: %v", err)
	}
	defer detailResponse.Body.Close()
	detailBody, err := io.ReadAll(detailResponse.Body)
	if err != nil {
		t.Fatalf("read detail response: %v", err)
	}
	if !strings.Contains(string(detailBody), "无法恢复") {
		t.Fatal("purged detail page does not explain irreversible deletion")
	}
	if strings.Contains(string(detailBody), "purged secret text") {
		t.Fatal("purged detail page leaked purged content")
	}

	var entry ArchiveEntry
	status := getJSON(t, server.URL+"/api/archive/purged-record", &entry)
	if status != http.StatusOK {
		t.Fatalf("GET archive entry status = %d", status)
	}
	if entry.Status != RecordPurged || entry.ContentAvailable {
		t.Fatalf("archive entry = %+v", entry)
	}
}

func TestHTTPPolicyCleanupAndLegalHoldFlow(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	service := newTestService(t, clock, 1)
	server := httptest.NewServer(Handler(service))
	defer server.Close()
	client := server.Client()

	status, body := doJSON(t, client, http.MethodPut, server.URL+"/api/policy", map[string]any{
		"session_days": 5,
		"batch_size":   1,
	})
	if status != http.StatusOK {
		t.Fatalf("PUT policy status = %d body=%s", status, body)
	}
	status, body = doJSON(t, client, http.MethodPost, server.URL+"/api/records", map[string]any{
		"id":         "api-expired",
		"kind":       "session",
		"subject_id": "user-42",
		"created_at": clock.now.Add(-30 * 24 * time.Hour).Format(time.RFC3339),
		"content":    "conversation transcript",
	})
	if status != http.StatusCreated {
		t.Fatalf("POST record status = %d body=%s", status, body)
	}
	status, body = doJSON(t, client, http.MethodPost, server.URL+"/api/cleanup", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("POST cleanup status = %d body=%s", status, body)
	}

	var batches struct {
		Batches []DeletionBatch `json:"batches"`
	}
	status = getJSON(t, server.URL+"/api/cleanup/batches", &batches)
	if status != http.StatusOK || len(batches.Batches) != 1 {
		t.Fatalf("batches status=%d count=%d", status, len(batches.Batches))
	}
	if !batches.Batches[0].CacheVerified {
		t.Fatal("cleanup batch cache was not verified")
	}

	status, body = doJSON(t, client, http.MethodPost, server.URL+"/api/holds", map[string]any{
		"record_id": "api-expired",
		"reason":    "late preservation request",
	})
	if status != http.StatusConflict || !strings.Contains(body, string(CodeAlreadyPurged)) {
		t.Fatalf("late hold status=%d body=%s", status, body)
	}

	status, body = doJSON(t, client, http.MethodPost, server.URL+"/api/records", map[string]any{
		"id":      "api-held",
		"kind":    "prompt",
		"content": "held prompt",
	})
	if status != http.StatusCreated {
		t.Fatalf("POST held record status=%d body=%s", status, body)
	}
	var hold LegalHold
	status, body = doJSONInto(t, client, http.MethodPost, server.URL+"/api/holds", map[string]any{
		"record_id":  "api-held",
		"reason":     "ongoing investigation",
		"created_by": "legal-team",
	}, &hold)
	if status != http.StatusCreated {
		t.Fatalf("POST hold status=%d body=%s", status, body)
	}
	status, body = doJSON(t, client, http.MethodDelete, server.URL+"/api/holds/"+hold.ID, nil)
	if status != http.StatusOK {
		t.Fatalf("DELETE hold status=%d body=%s", status, body)
	}
}

func getJSON(t *testing.T, url string, destination any) int {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		if err := json.NewDecoder(response.Body).Decode(destination); err != nil {
			t.Fatalf("decode %s: %v", url, err)
		}
	}
	return response.StatusCode
}

func doJSON(t *testing.T, client *http.Client, method, url string, value any) (int, string) {
	t.Helper()
	status, body, _ := doJSONRaw(t, client, method, url, value)
	return status, body
}

func doJSONInto(t *testing.T, client *http.Client, method, url string, value any, destination any) (int, string) {
	t.Helper()
	status, body, response := doJSONRaw(t, client, method, url, value)
	if status == http.StatusCreated || status == http.StatusOK {
		if err := json.NewDecoder(response).Decode(destination); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return status, body
}

func doJSONRaw(t *testing.T, client *http.Client, method, url string, value any) (int, string, io.Reader) {
	t.Helper()
	var payload io.Reader
	if value != nil {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("encode request: %v", err)
		}
		payload = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, url, payload)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Actor", "http-test")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return response.StatusCode, string(body), bytes.NewReader(body)
}
