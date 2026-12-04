package store

import (
	"path/filepath"
	"testing"

	"consistencyeval/internal/eval"
)

func TestSaveAndLoadRoundTrip(t *testing.T) {
	archive := New(t.TempDir())
	report := &eval.Report{
		GeneratedAt: "2026-12-05T00:00:00Z",
		TotalCases:  3,
		Conflicts: []eval.Conflict{
			{ID: "CF-001", Type: eval.TypeRiskLeak, Severity: "high", Description: "test"},
		},
		RefusalSamples: []eval.RefusalSample{
			{CaseID: "X-1", PolicyVersion: "v2.0", Text: "blocked"},
		},
	}
	if err := archive.Save(report); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if filepath.Base(archive.Path()) != "consistency_report.json" {
		t.Fatalf("unexpected archive path %s", archive.Path())
	}
	loaded, err := archive.Load()
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if loaded.TotalCases != 3 || len(loaded.Conflicts) != 1 || len(loaded.RefusalSamples) != 1 {
		t.Fatalf("round-trip mismatch: %+v", loaded)
	}
	if loaded.Conflicts[0].Type != eval.TypeRiskLeak {
		t.Fatalf("conflict type lost: %s", loaded.Conflicts[0].Type)
	}
}

func TestLoadMissingReturnsNotFound(t *testing.T) {
	archive := New(t.TempDir())
	if _, err := archive.Load(); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
