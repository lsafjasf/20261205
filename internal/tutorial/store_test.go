package tutorial

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTutorialProgressNeverTouchesAuthorizationFile(t *testing.T) {
	dir := t.TempDir()

	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	now := time.Date(2026, 12, 5, 3, 0, 0, 0, time.UTC)

	if err := store.RecordView("insight-briefing", "page-1", now); err != nil {
		t.Fatalf("record view: %v", err)
	}
	if err := store.MarkCompleted("insight-briefing", now.Add(time.Minute)); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if err := store.Defer("weather-lens", now.Add(2*time.Minute)); err != nil {
		t.Fatalf("defer: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "authorizations.json")); !os.IsNotExist(err) {
		t.Fatalf("tutorial store must never create authorization file, got err=%v", err)
	}

	reopened, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()

	if !reopened.IsCompleted("insight-briefing") {
		t.Fatal("completion should survive reload")
	}
	progress := reopened.Progress("weather-lens")
	if !progress.Deferred {
		t.Fatal("deferred state should survive reload")
	}
	other := reopened.Progress("unknown-feature")
	if other.Completed || other.Deferred {
		t.Fatal("unknown feature must have zero-value progress")
	}
}

func TestRecordViewDeduplicatesPages(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	now := time.Now()
	if err := store.RecordView("feature", "page-1", now); err != nil {
		t.Fatalf("view 1: %v", err)
	}
	if err := store.RecordView("feature", "page-1", now.Add(time.Minute)); err != nil {
		t.Fatalf("view 2: %v", err)
	}
	pages := store.Progress("feature").ViewedPages
	if len(pages) != 1 || pages[0] != "page-1" {
		t.Fatalf("expected one deduplicated page, got %v", pages)
	}
}
