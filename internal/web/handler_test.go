package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"secfeed/internal/anomaly"
	"secfeed/internal/mask"
	"secfeed/internal/model"
	"secfeed/internal/pipeline"
	"secfeed/internal/storage"
)

func newTestHandler(t *testing.T) (*Handler, *pipeline.Pipeline, string) {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := mask.New([]byte("web-test-salt"))
	engine, err := anomaly.Load(m)
	if err != nil {
		t.Fatal(err)
	}
	pipe := pipeline.New(store, m, engine)
	h, err := New(pipe)
	if err != nil {
		t.Fatal(err)
	}

	ev, err := pipe.Ingest(pipeline.IngestRequest{
		CorrelationID: "INC-WEB",
		Type:          model.TypeTool,
		Timestamp:     time.Now().UTC(),
		Actor:         "runner",
		Payload:       map[string]any{"host": "see 10.0.0.12"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return h, pipe, ev.EventID
}

func TestRoutes(t *testing.T) {
	h, _, eventID := newTestHandler(t)
	srv := httptest.NewServer(h.Router())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK ||
		!strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("索引页异常: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	resp.Body.Close()

	resp, err = http.Get(srv.URL + "/incidents/INC-WEB")
	if err != nil {
		t.Fatal(err)
	}
	body := make([]byte, 4096)
	n, _ := resp.Body.Read(body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body[:n]), "INC-WEB") {
		t.Fatalf("事件页渲染异常: %d", resp.StatusCode)
	}

	resp, err = http.Get(srv.URL + "/incidents/NOPE")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("未知事件应 404，实际 %d", resp.StatusCode)
	}

	// 确认证据后再撤销，必须得到 409。
	if _, err := h.pipe.ConfirmEvidence(eventID, "lead", "原因"); err != nil {
		t.Fatal(err)
	}
	resp, err = http.Post(srv.URL+"/api/revoke", "application/json",
		strings.NewReader(`{"event_id":"`+eventID+`","operator":"x","reason":"y"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("证据不可变应返回 409，实际 %d", resp.StatusCode)
	}
}

func TestIngestBadRequest(t *testing.T) {
	h, _, _ := newTestHandler(t)
	srv := httptest.NewServer(h.Router())
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/events", "application/json",
		strings.NewReader(`{"unknown_field":1}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("未知字段应 400，实际 %d", resp.StatusCode)
	}
}
