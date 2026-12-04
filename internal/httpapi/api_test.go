package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lsafjasf/20261205/internal/service"
	"github.com/lsafjasf/20261205/internal/store"
)

type stubGen struct{}

func (stubGen) Regenerate(req service.RegenRequest) (service.RegenResult, error) {
	res := service.RegenResult{Text: "freshly generated"}
	for _, h := range req.EvidenceHints {
		res.Citations = append(res.Citations, store.Citation{ID: h.CitationID})
		res.Evidence = append(res.Evidence, store.Evidence{
			SourceID: h.SourceID, SourceVersion: h.SourceVersion,
			Locator: h.Locator, Quote: h.Quote, CreatedAt: time.Now().UTC(),
		})
	}
	return res, nil
}

func setupServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_ = st.PutSource(store.Source{ID: "src-1", Title: "T", Version: 1, UpdatedAt: now})
	loc := store.Locator{AttachmentID: "att-1", Page: 1, Line: 1, CharStart: 0, CharEnd: 4}
	ev := store.Evidence{SourceID: "src-1", SourceVersion: 1, Locator: loc, Quote: "q", CreatedAt: now}
	ev.ID = service.HashEvidence(ev)
	ev.Hash = ev.ID
	_ = st.PutEvidence(ev)
	attPath := filepath.Join("attachments", "att-1.txt")
	_ = os.WriteFile(filepath.Join(st.Dir(), attPath), []byte("q content"), 0o644)
	_ = st.PutAttachment(store.Attachment{
		ID: "att-1", SourceID: "src-1", Name: "att-1.txt",
		MediaType: "text/plain", File: attPath,
	})
	_ = st.PutDocument(store.Document{
		ID: "doc-1", Title: "D", CreatedAt: now, UpdatedAt: now,
		Sentences: []store.Sentence{{
			ID: "sen-1", Text: "sentence",
			Citations: []store.Citation{{ID: "cit-1", EvidenceID: ev.ID}},
		}},
	})
	svc := service.New(st, stubGen{})
	return New(svc, st).Handler()
}

func TestHTTPStaleRegenerateAndCopyFlow(t *testing.T) {
	h := setupServer(t)

	// Hover/expand/jump share one resolution endpoint.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/citations/cit-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("citation status = %d", rec.Code)
	}
	var citResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &citResp)
	if citResp["stale"].(bool) {
		t.Fatal("citation should start fresh")
	}

	// Source refresh marks the citation stale.
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sources/src-1/refresh",
		strings.NewReader(`{"new_quotes":{"att-1":"q2"}}`))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/citations/cit-1", nil))
	_ = json.Unmarshal(rec.Body.Bytes(), &citResp)
	if !citResp["stale"].(bool) {
		t.Fatal("citation must be stale after refresh")
	}

	// Regenerate through the local mock re-pins to the fresh version.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/documents/doc-1/sentences/sen-1/regenerate", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("regenerate status = %d body=%s", rec.Code, rec.Body.String())
	}
	var updated store.Sentence
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if updated.Citations[0].Stale {
		t.Fatal("regenerated citation must be fresh")
	}

	// Copy text keeps the stable source identifier.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/documents/doc-1/copy", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "source=src-1") {
		t.Fatalf("copy text must keep stable source id, body=%q", rec.Body.String())
	}
}

func TestHTTPPagesReadable(t *testing.T) {
	h := setupServer(t)
	for _, path := range []string{"/", "/hover/cit-1", "/back/cit-1"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", path, rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s not html", path)
		}
	}
}
