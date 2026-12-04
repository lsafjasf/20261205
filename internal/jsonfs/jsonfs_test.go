package jsonfs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAndLoadRoundTrip(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	want := map[string]any{"version": 1, "ok": true, "items": []string{"a", "b"}}
	if err := store.WriteAtomically("state.json", want); err != nil {
		t.Fatalf("write: %v", err)
	}

	var got map[string]any
	if err := store.Load("state.json", &got); err != nil {
		t.Fatalf("load: %v", err)
	}
	if got["ok"] != true {
		t.Fatalf("unexpected payload: %v", got)
	}

	var missing map[string]any
	if err := store.Load("never-written.json", &missing); err != nil {
		t.Fatalf("missing file should be treated as empty, got %v", err)
	}
}

func TestLeafNamesCannotEscapeDirectory(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	for _, name := range []string{"../escape.json", "a/b.json", "/abs/path.json", "..", ""} {
		if err := store.WriteAtomically(name, map[string]int{"v": 1}); err == nil {
			t.Fatalf("expected rejection for %q", name)
		}
	}
	if entries, err := os.ReadDir(store.dir); err != nil || len(entries) != 0 {
		files, _ := filepath.Glob(filepath.Join(store.dir, "*"))
		t.Fatalf("data dir should stay empty, entries=%v files=%v", entries, files)
	}
}
