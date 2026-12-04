package store_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"retention-sim/internal/mock"
	"retention-sim/internal/store"
)

func TestStateRoundTrip(t *testing.T) {
	seed := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	state := mock.NewState(mock.Build(seed))
	path := filepath.Join(t.TempDir(), "state.json")
	if err := store.SaveState(path, state); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Policy.Revision != state.Policy.Revision {
		t.Fatalf("revision = %d", loaded.Policy.Revision)
	}
	if len(loaded.Artifacts) != len(state.Artifacts) {
		t.Fatalf("artifacts = %d, want %d", len(loaded.Artifacts), len(state.Artifacts))
	}
	if loaded.Policy.Defaults.Prompt.Duration() != state.Policy.Defaults.Prompt.Duration() {
		t.Fatalf("duration did not round-trip: %s", loaded.Policy.Defaults.Prompt)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestWriteJSONCreatesParentDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "report.json")
	if err := store.WriteJSON(path, map[string]string{"status": "ok"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
