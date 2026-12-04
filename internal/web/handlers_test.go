package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"reviewqueue/internal/domain"
	"reviewqueue/internal/mock"
	"reviewqueue/internal/service"
	"reviewqueue/internal/store"
)

func setupServer(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()
	root := t.TempDir()
	st := store.New(root)
	if err := st.EnsureDirs(); err != nil {
		t.Fatalf("ensure dirs: %v", err)
	}

	changes := []domain.ChangeEvent{
		{
			ID:       "chg-1",
			SourceID: "doc-1",
			Reason:   domain.InvalidationReason{Code: "SOURCE_UPDATED", Message: "来源更新"},
			AffectedSentences: []domain.AffectedSentence{
				{SentenceID: "s1", SourceID: "doc-1", OldText: "旧", NewText: "新"},
			},
		},
	}
	answers := []domain.HistoricalAnswer{
		{
			AnswerID: "ans-a", Question: "问题A", Content: "旧", Version: 1,
			Citations: []domain.Citation{
				{CitationID: "c-a", SourceID: "doc-1", SentenceID: "s1", Quote: "旧"},
			},
			ChangeIDs: []string{"chg-1"},
		},
		{
			AnswerID: "ans-b", Question: "问题B", Content: "旧B", Version: 1,
			Citations: []domain.Citation{
				{CitationID: "c-b", SourceID: "doc-1", SentenceID: "s1", Quote: "旧"},
			},
			ChangeIDs: []string{"chg-1"},
		},
	}
	if err := store.WriteJSONAtomic(filepath.Join(st.SeedDir(), "changes.json"), changes); err != nil {
		t.Fatalf("write changes: %v", err)
	}
	if err := store.WriteJSONAtomic(filepath.Join(st.SeedDir(), "answers.json"), answers); err != nil {
		t.Fatalf("write answers: %v", err)
	}
	fixture := `{"candidates":[{"answer_id":"ans-a","change_id":"chg-1","new_content":"新A",
		"new_citations":[{"citation_id":"c-a-v2","source_id":"doc-1","sentence_id":"s1","quote":"新"}],"source":"local-mock-fixture"},
		{"answer_id":"ans-b","change_id":"chg-1","new_content":"新B",
		"new_citations":[{"citation_id":"c-b-v2","source_id":"doc-1","sentence_id":"s1","quote":"新"}],"source":"local-mock-fixture"}]}`
	if err := os.WriteFile(filepath.Join(st.SeedDir(), "mock_candidates.json"),
		[]byte(fixture), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	repo, err := service.LoadRepository(st.SeedDir())
	if err != nil {
		t.Fatalf("load repo: %v", err)
	}
	provider, err := mock.NewProvider(st.SeedDir())
	if err != nil {
		t.Fatalf("mock provider: %v", err)
	}
	svc := service.New(st, provider)
	if _, err := svc.InitQueue(repo); err != nil {
		t.Fatalf("init queue: %v", err)
	}
	handler, err := NewHandler(svc, repo)
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}
	return handler.Routes(), st
}

func TestQueueAndReviewFlow(t *testing.T) {
	router, st := setupServer(t)

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("queue page status = %d", resp.Code)
	}
	if !strings.Contains(resp.Body.String(), "chg-1") ||
		!strings.Contains(resp.Body.String(), "ans-a") {
		t.Fatalf("queue page missing merged item content: %s", resp.Body.String())
	}

	form := url.Values{
		"action":      {domain.ActionRegenerate},
		"reviewed_by": {"tester"},
		"note":        {"e2e"},
	}
	resp = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/items/item-001/review", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusSeeOther {
		t.Fatalf("review redirect status = %d", resp.Code)
	}
	location := resp.Header().Get("Location")
	if !strings.HasPrefix(location, "/receipts/") {
		t.Fatalf("unexpected redirect location %s", location)
	}

	resp = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, location, nil)
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("receipt page status = %d", resp.Code)
	}
	body := resp.Body.String()
	if !strings.Contains(body, "ans-a") || !strings.Contains(body, "ans-b") {
		t.Fatalf("receipt must list confirmations for both answers: %s", body)
	}
	if !strings.Contains(body, "output/regenerate/") {
		t.Fatalf("receipt must link JSON result files: %s", body)
	}

	for _, answerID := range []string{"ans-a", "ans-b"} {
		if _, err := st.LoadAnswerConfirmation(answerID); err != nil {
			t.Fatalf("confirmation file missing for %s: %v", answerID, err)
		}
	}

	resp = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/items/item-001/review", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("duplicate review should be rejected, got %d", resp.Code)
	}
}
