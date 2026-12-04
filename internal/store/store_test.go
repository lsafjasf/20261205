package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"clarifywizard/internal/wizard"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "session.json")
	fileStore := New(path)

	if _, err := fileStore.Load(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Load before save = %v, want ErrNotFound", err)
	}

	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	session := &wizard.Session{
		ID:          "s1",
		Requirement: "登录功能",
		Questions: []*wizard.Question{
			{ID: "q1", Text: "问题", Status: wizard.StatusSkipped},
		},
		Evidence: []*wizard.Evidence{
			{ID: "ev-1", Content: "新证据", ArrivedAt: now},
		},
		SkipRecords: []wizard.SkipRecord{
			{QuestionID: "q1", SkippedAt: now, Reason: "待定"},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := fileStore.Save(session); err != nil {
		t.Fatal(err)
	}

	loaded, err := fileStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != "s1" || loaded.Requirement != "登录功能" {
		t.Fatalf("loaded session mismatch: %+v", loaded)
	}
	if len(loaded.SkipRecords) != 1 || loaded.SkipRecords[0].QuestionID != "q1" {
		t.Fatalf("skip records lost: %+v", loaded.SkipRecords)
	}
	if len(loaded.Evidence) != 1 || loaded.Evidence[0].Content != "新证据" {
		t.Fatalf("evidence lost: %+v", loaded.Evidence)
	}
	if loaded.Questions[0].Status != wizard.StatusSkipped {
		t.Fatalf("question status lost: %s", loaded.Questions[0].Status)
	}
}

func TestSaveIsAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	fileStore := New(path)
	original := &wizard.Session{ID: "s1", Requirement: "第一版"}
	if err := fileStore.Save(original); err != nil {
		t.Fatal(err)
	}

	entries, err := filepath.Glob(filepath.Join(filepath.Dir(path), "*.tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}
