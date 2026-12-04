package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"crossdevicesync/internal/session"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return st
}

func TestRecordOperationDeduplicatesByEntryID(t *testing.T) {
	st := newTestStore(t)
	op := Operation{
		EntryID:   "op-1",
		DeviceID:  "d1",
		SessionID: "s1",
		Action:    "sync",
		At:        time.Now().UTC(),
	}
	if err := st.RecordOperation(op); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordOperation(op); err != nil {
		t.Fatal(err)
	}

	state, ok := st.DeviceState("d1")
	if !ok {
		t.Fatal("device state missing")
	}
	if len(state.Operations) != 1 {
		t.Fatalf("expected 1 deduplicated operation, got %d", len(state.Operations))
	}

	// Different entry id on the same device appends a new entry.
	op.EntryID = "op-2"
	if err := st.RecordOperation(op); err != nil {
		t.Fatal(err)
	}
	state, _ = st.DeviceState("d1")
	if len(state.Operations) != 2 {
		t.Fatalf("expected 2 operations, got %d", len(state.Operations))
	}
}

func TestMarkSyncStoresLastSyncTime(t *testing.T) {
	st := newTestStore(t)
	now := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	if err := st.MarkSync("d1", now); err != nil {
		t.Fatal(err)
	}
	state, ok := st.DeviceState("d1")
	if !ok || state.LastSyncAt == nil || !state.LastSyncAt.Equal(now) {
		t.Fatalf("unexpected device state: %+v", state)
	}
}

func TestPersistedJSONReloadsState(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	sess := &session.Session{ID: "s1", ModelVersion: "v1"}
	if err := st.CreateSession(sess); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordOperation(Operation{EntryID: "e1", DeviceID: "d1", Action: "sync", At: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := Open(dir)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	got, err := reloaded.GetSession("s1")
	if err != nil || got.ModelVersion != "v1" {
		t.Fatalf("session not reloaded correctly: %+v err=%v", got, err)
	}
	state, ok := reloaded.DeviceState("d1")
	if !ok || len(state.Operations) != 1 {
		t.Fatalf("device log not reloaded: %+v", state)
	}
}

func TestSnapshotAtSupportsThreeWayMergeBase(t *testing.T) {
	st := newTestStore(t)
	sess := &session.Session{ID: "s1", ModelVersion: "v1"}
	if err := st.CreateSession(sess); err != nil {
		t.Fatal(err)
	}
	sess2 := *sess
	sess2.ModelVersion = "v2"
	if err := st.ApplyMerge(&sess2, nil); err != nil {
		t.Fatal(err)
	}

	base, err := st.SnapshotAt("s1", 1)
	if err != nil || base.ModelVersion != "v1" {
		t.Fatalf("expected v1 base snapshot, got %+v err=%v", base, err)
	}
	current, err := st.GetSession("s1")
	if err != nil || current.ModelVersion != "v2" || current.Revision != 2 {
		t.Fatalf("unexpected current session: %+v err=%v", current, err)
	}
}

func TestApplyMergeConflictIDsAreNotDuplicated(t *testing.T) {
	st := newTestStore(t)
	if err := st.CreateSession(&session.Session{ID: "s1"}); err != nil {
		t.Fatal(err)
	}
	conflict := session.Conflict{ID: "c1", SessionID: "s1", Kind: session.ConflictParagraph, Resolution: session.ResolutionUnresolved}
	merged := &session.Session{ID: "s1"}
	if err := st.ApplyMerge(merged, []session.Conflict{conflict}); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyMerge(merged, []session.Conflict{conflict}); err != nil {
		t.Fatal(err)
	}
	conflicts, err := st.ListConflicts("s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 {
		t.Fatalf("conflict must be upserted once, got %d", len(conflicts))
	}
}

func TestStoreUsesKnownJSONFileNames(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession(&session.Session{ID: "s1"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sessions.json", "devices.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected persisted file %s: %v", name, err)
		}
	}
}
