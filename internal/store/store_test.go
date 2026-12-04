package store

import (
	"os"
	"path/filepath"
	"testing"

	"toolpolicy/internal/model"
)

func TestJSONRoundTripAndStateHistory(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "evaluation.json")
	value := model.Evaluation{PolicyVersion: "test", Summary: model.Summary{TotalCases: 1}}
	if err := WriteJSON(jsonPath, value); err != nil {
		t.Fatal(err)
	}
	var decoded model.Evaluation
	if err := ReadJSON(jsonPath, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.PolicyVersion != value.PolicyVersion {
		t.Fatalf("decoded policy=%q", decoded.PolicyVersion)
	}

	statePath := filepath.Join(dir, "tool-states.jsonl")
	changes := []any{
		model.StateChange{ToolID: "repo.write", From: "active", To: "restricted"},
		model.StateChange{ToolID: "profile.update", From: "active", To: "quarantined"},
	}
	if err := AppendJSONL(statePath, changes); err != nil {
		t.Fatal(err)
	}
	if err := AppendJSONL(statePath, changes[:1]); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadStateChanges(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 3 || loaded[2].ToolID != "repo.write" {
		t.Fatalf("loaded state history=%+v", loaded)
	}
	if err := ResetFile(statePath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Fatalf("state file still exists: %v", err)
	}
}
