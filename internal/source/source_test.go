package source

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestMockProviderGetPagesConcurrent(t *testing.T) {
	provider := DefaultMockProvider()
	pages, err := provider.GetPages(context.Background(), []string{"src-1", "src-1", "src-3", "src-5"})
	if err != nil {
		t.Fatalf("GetPages failed: %v", err)
	}
	if len(pages) != 3 {
		t.Fatalf("pages = %d, want 3 de-duplicated", len(pages))
	}
	if pages["src-3"].Title != "context 包指南" {
		t.Errorf("unexpected page: %+v", pages["src-3"])
	}

	if _, err := provider.GetPage(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing page err = %v, want ErrNotFound", err)
	}
}

func TestHTTPProvider(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.URL.Path != "/sources/src-9" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(Page{
			SourceID: "src-9",
			Title:    "HTTP 来源页",
			URL:      "https://example.test/http",
		})
	}))
	defer server.Close()

	provider := NewHTTPProvider(server.URL)
	page, err := provider.GetPage(context.Background(), "src-9")
	if err != nil {
		t.Fatalf("GetPage failed: %v", err)
	}
	if page.Title != "HTTP 来源页" {
		t.Errorf("title = %q", page.Title)
	}

	pages, err := provider.GetPages(context.Background(), []string{"src-9"})
	if err != nil || len(pages) != 1 {
		t.Fatalf("GetPages = %v, %v", pages, err)
	}

	if _, err := provider.GetPage(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("not found err = %v, want ErrNotFound", err)
	}
	if atomic.LoadInt32(&calls) != 3 {
		t.Errorf("server calls = %d, want 3", calls)
	}
}
