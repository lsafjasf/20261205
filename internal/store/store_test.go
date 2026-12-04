package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"promptmatrix/internal/matrix"
)

func TestSaveLoadAndVersionSnapshots(t *testing.T) {
	st, m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.Template = matrix.Template{ID: "t", Body: "b {{.x}}", Version: 1}
	m.Inputs = []matrix.InputSet{{ID: "in", Variables: map[string]string{"x": "1"}}}
	m.Languages = []string{"en"}
	m.Models = []string{"m"}
	m.Results = []*matrix.Result{{
		Combo:    matrix.Combo{InputID: "in", Language: "en", Model: "m"},
		Expected: "e",
		Status:   matrix.StatusPending,
	}}

	st.Lock()
	if err := st.SaveMatrix(m); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveVersion(1, "first", m); err != nil {
		t.Fatal(err)
	}
	st.Unlock()

	// File content is real JSON.
	raw, err := os.ReadFile(filepath.Join(st.Dir, "matrix.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"id": "t"`) {
		t.Fatalf("matrix.json not written as JSON: %s", raw)
	}

	loaded, err := st.LoadMatrix()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Template.ID != "t" || len(loaded.Results) != 1 {
		t.Fatalf("round trip mismatch: %+v", loaded)
	}

	latest, err := st.LatestVersion()
	if err != nil || latest != 1 {
		t.Fatalf("latest version = %d, err %v", latest, err)
	}
	snap, err := st.LoadVersion(1)
	if err != nil || snap.Matrix.Template.ID != "t" {
		t.Fatalf("snapshot load failed: %+v err=%v", snap, err)
	}
	versions, err := st.ListVersions()
	if err != nil || len(versions) != 1 || versions[0].Matrix != nil {
		t.Fatalf("list should omit payload: %+v err=%v", versions, err)
	}

	st.Lock()
	if err := st.AppendEvent(Event{Action: ActionConfirm, Actor: "a"}); err != nil {
		t.Fatal(err)
	}
	st.Unlock()
	events, err := st.LoadEvents()
	if err != nil || len(events) != 1 || events[0].Action != ActionConfirm {
		t.Fatalf("audit round trip failed: %+v err=%v", events, err)
	}
}
