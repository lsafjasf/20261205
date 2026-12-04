package export_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"sessionexport/internal/export"
	"sessionexport/internal/importer"
	"sessionexport/internal/mockserver"
	"sessionexport/internal/redact"
	"sessionexport/internal/session"
)

func seedStore() *session.Store {
	return session.NewStore(session.Session{
		ID: "sess-t", OwnerID: "user-1",
		Messages: []session.Message{
			{ID: "m1", Role: "user", Content: "q", AuthorEmail: "a@b.com"},
			{ID: "m2", Role: "assistant", Content: "a", ModelVersionID: "mv-gpt4o-2026",
				Citations: []session.Citation{{
					ID: "c1", MessageID: "m2", SourceMessageID: "m1", Quote: "q"}},
				ToolCalls: []session.ToolCall{{
					ID: "t1", MessageID: "m2", Name: "search", APIToken: "tok"}}},
		},
	})
}

func writeEdits(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "edits.json")
	data := `[{"message_id":"m2","editor":"ed@x.com","edited_at":"2026-12-05T00:00:00Z","summary":"s","words_changed":3}]`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExportWithConcurrentChangeProducesNewSnapshot(t *testing.T) {
	mock, err := mockserver.New(mockserver.DefaultModels)
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	dir := t.TempDir()
	store := seedStore()
	mutated := 0
	hook := func() { // simulates the session changing mid-export
		if mutated < 2 {
			mutated++
			store.AddMessage(session.Message{
				ID: fmt.Sprintf("m-late-%d", mutated), Role: "user", Content: "late"})
		}
	}

	res, err := export.Run(store, mock.URL(), redact.LevelInternal,
		writeEdits(t, dir), filepath.Join(dir, "out"), hook, hook)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 3 {
		t.Fatalf("expected 3 snapshots (2 mid-export changes), got %d", len(res.Files))
	}

	data, err := os.ReadFile(res.Files[len(res.Files)-1])
	if err != nil {
		t.Fatal(err)
	}
	var b export.Bundle
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	if len(b.ModelVersions) != 1 || b.ModelVersions[0].ID != "mv-gpt4o-2026" {
		t.Errorf("model versions from mock = %+v", b.ModelVersions)
	}
	if b.ModelVersions[0].InternalEndpoint != "" {
		t.Errorf("internal endpoint should be dropped at internal level")
	}
	if len(b.HumanEdits) != 1 {
		t.Errorf("human edits = %d", len(b.HumanEdits))
	}
}

func TestImportKeepsCitationsResolvable(t *testing.T) {
	mock, err := mockserver.New(mockserver.DefaultModels)
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	dir := t.TempDir()
	res, err := export.Run(seedStore(), mock.URL(), redact.LevelFull,
		writeEdits(t, dir), filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}

	imp, err := importer.Run(res.Files[len(res.Files)-1], filepath.Join(dir, "imp"))
	if err != nil {
		t.Fatal(err)
	}

	link, ok := importer.ResolveCitation(imp.Mapping, "c1")
	if !ok {
		t.Fatal("citation c1 not resolvable after import")
	}
	if link.OriginalSourceMessageID != "m1" {
		t.Errorf("original source = %q", link.OriginalSourceMessageID)
	}
	if link.SourceMessageID != imp.Mapping.MessageIDMap["m1"] {
		t.Errorf("remapped source %q does not match message map", link.SourceMessageID)
	}

	// The imported session itself must carry the remapped pointer.
	found := imp.Session.Messages[1].Citations[0].SourceMessageID
	if found != imp.Mapping.MessageIDMap["m1"] {
		t.Errorf("imported citation source = %q", found)
	}
	if _, err := os.Stat(imp.MappingFile); err != nil {
		t.Errorf("mapping file missing: %v", err)
	}
}
