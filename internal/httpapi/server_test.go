package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-degrade-ladder/internal/degrade"
)

func testServer(t *testing.T) (*Server, http.Handler, time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 5, 4, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	archivePath := filepath.Join(t.TempDir(), "status-archive.json")
	api := NewServer(
		degrade.NewEngine(degrade.DefaultPolicy(), now),
		degrade.NewMock(now),
		archivePath,
		logger,
	)
	if err := api.Tick(now); err != nil {
		t.Fatalf("initial Tick() error = %v", err)
	}
	return api, api.Handler(), now
}

func TestStatusAPIExposesLadderAndCurrentImpact(t *testing.T) {
	_, handler, _ := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/json") {
		t.Fatalf("content type = %q", got)
	}
	var response StatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if response.APIVersion != "v1" {
		t.Fatalf("api version = %q", response.APIVersion)
	}
	if len(response.Ladder) != 6 {
		t.Fatalf("ladder length = %d, want 6", len(response.Ladder))
	}
	if response.Snapshot.Stage.UserImpact == "" {
		t.Fatal("current stage has no user impact")
	}
	if !response.Policy.ReverseRelease || response.Policy.MaxLevelsPerTransition != 1 {
		t.Fatalf("recovery policy is not constrained: %+v", response.Policy)
	}
}

func TestMockControlAndArchiveAPI(t *testing.T) {
	api, handler, _ := testServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/mock/drill", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mock action status = %d, body=%s", rec.Code, rec.Body.String())
	}

	archiveReq := httptest.NewRequest(http.MethodGet, "/api/archive", nil)
	archiveRec := httptest.NewRecorder()
	handler.ServeHTTP(archiveRec, archiveReq)
	if archiveRec.Code != http.StatusOK {
		t.Fatalf("archive status = %d, body=%s", archiveRec.Code, archiveRec.Body.String())
	}
	var record degrade.ArchiveRecord
	if err := json.Unmarshal(archiveRec.Body.Bytes(), &record); err != nil {
		t.Fatalf("decode archive: %v", err)
	}
	if record.SchemaVersion != 1 || record.Current.UserImpact == "" {
		t.Fatalf("archive missing current impact: %+v", record.Current)
	}
	if api.archivePath == "" {
		t.Fatal("server archive path is empty")
	}
}

func TestStatusPageIsServedAndReadsAPI(t *testing.T) {
	_, handler, _ := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"五级降级阶梯", "/api/status", "恢复通道", "只读结果"} {
		if !strings.Contains(body, want) {
			t.Errorf("index page does not contain %q", want)
		}
	}
}

func TestUnknownMockActionIsRejected(t *testing.T) {
	_, handler, _ := testServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/mock/explode", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown action status = %d, want 400", rec.Code)
	}
}
