package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotPersistsOldAndNewValues(t *testing.T) {
	storage := New(t.TempDir())
	ref, err := storage.WriteSnapshot("migration_batch", "batch-1", map[string]any{
		"old_model": "legacy-1",
		"old_state": "unmigrated",
	}, map[string]any{
		"new_model": "next-2",
		"new_state": "running",
	}, map[string]string{"operation": "start"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(storage.Dir(), filepath.FromSlash(ref.File))
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("snapshot file missing: %v", err)
	}
	data, err := storage.ReadSnapshot(ref.File)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Before map[string]any `json:"before"`
		After  map[string]any `json:"after"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Before["old_model"] != "legacy-1" {
		t.Fatalf("before old value = %#v", payload.Before["old_model"])
	}
	if payload.After["new_model"] != "next-2" {
		t.Fatalf("after new value = %#v", payload.After["new_model"])
	}
}

func TestReadSnapshotRejectsTraversal(t *testing.T) {
	storage := New(t.TempDir())
	if _, err := storage.ReadSnapshot("../state.json"); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}
