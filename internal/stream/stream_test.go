package stream

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"a11yai/internal/archive"
	"a11yai/internal/mock"
)

func testEvents(store *mock.Store) []Event {
	return []Event{
		{ID: "evt-1", Name: "stream", Data: map[string]any{"text": "第一段"}},
		{ID: "evt-2", Name: "tool_status", Data: map[string]any{
			"toolId": "search", "status": "waiting",
			"label": store.Waiting.Label, "message": store.Waiting.Message,
		}},
		{ID: "evt-3", Name: "done", Data: map[string]any{"message": "完成"}},
	}
}

func newArchivers(t *testing.T) (*archive.Archiver, *archive.Archiver) {
	t.Helper()
	dir := t.TempDir()
	streamArc, err := archive.New(filepath.Join(dir, "stream.json"))
	if err != nil {
		t.Fatal(err)
	}
	toolArc, err := archive.New(filepath.Join(dir, "tool.json"))
	if err != nil {
		t.Fatal(err)
	}
	return streamArc, toolArc
}

func TestServePushesAllEventsAndArchives(t *testing.T) {
	store, err := mock.Load("../../data")
	if err != nil {
		t.Fatal(err)
	}
	streamArc, toolArc := newArchivers(t)

	req := httptest.NewRequest(http.MethodGet, "/api/stream", nil)
	rec := httptest.NewRecorder()
	if err := Serve(rec, req, testEvents(store), streamArc, toolArc); err != nil {
		t.Fatalf("Serve 返回错误: %v", err)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "id: evt-1") || !strings.Contains(body, "event: stream") {
		t.Fatalf("SSE 输出缺少事件帧:\n%s", body)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/event-stream") {
		t.Fatalf("Content-Type 不正确: %s", got)
	}

	if len(streamArc.Events()) != 2 {
		t.Fatalf("流式归档应有 2 条（stream + done），got %d", len(streamArc.Events()))
	}
	if len(toolArc.Events()) != 1 || toolArc.Events()[0].Status != "waiting" {
		t.Fatalf("工具状态归档不正确: %+v", toolArc.Events())
	}
}

func TestServeResumesFromLastEventID(t *testing.T) {
	store, err := mock.Load("../../data")
	if err != nil {
		t.Fatal(err)
	}
	streamArc, toolArc := newArchivers(t)

	req := httptest.NewRequest(http.MethodGet, "/api/stream", nil)
	req.Header.Set("Last-Event-ID", "evt-2")
	rec := httptest.NewRecorder()
	if err := Serve(rec, req, testEvents(store), streamArc, toolArc); err != nil {
		t.Fatalf("Serve 返回错误: %v", err)
	}

	body := rec.Body.String()
	if strings.Contains(body, "evt-1") || strings.Contains(body, "evt-2") {
		t.Fatalf("续传时不得重复发送已读事件:\n%s", body)
	}
	if !strings.Contains(body, "id: evt-3") {
		t.Fatalf("续传应只发送 evt-3:\n%s", body)
	}
	if len(streamArc.Events()) != 1 {
		t.Fatalf("续传后流式归档只应新增 1 条，got %d", len(streamArc.Events()))
	}
	if len(toolArc.Events()) != 0 {
		t.Fatalf("续传不应重复归档工具状态，got %d", len(toolArc.Events()))
	}
}

func TestEventNumber(t *testing.T) {
	if eventNumber("evt-42") != 42 || eventNumber("") != 0 {
		t.Fatal("eventNumber 解析异常")
	}
}
