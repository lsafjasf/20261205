package mock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"promptmatrix/internal/matrix"
)

func TestRenderAndRespondAreDeterministic(t *testing.T) {
	p := NewFromMap(nil)
	vars := map[string]string{"greeting": "Hi", "tone": "casual", "language": "en"}
	prompt, err := p.Render("Say {{.greeting}} ({{.tone}}, {{.language}})", vars)
	if err != nil {
		t.Fatal(err)
	}
	combo := matrix.Combo{InputID: "in", Language: "en", Model: "m1"}
	first := p.Respond(combo, prompt)
	second := p.Respond(combo, prompt)
	if first != second {
		t.Fatalf("mock responses must be deterministic: %q vs %q", first, second)
	}
	if !strings.Contains(first, "mock:m1|en|in") {
		t.Fatalf("response should encode combo identity, got %q", first)
	}
}

func TestRenderRejectsMissingVariable(t *testing.T) {
	p := NewFromMap(nil)
	if _, err := p.Render("Hello {{.missing}}", map[string]string{}); err == nil {
		t.Fatal("expected error for missing template variable")
	}
}

func TestOverridesForceResponse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overrides.json")
	if err := os.WriteFile(path, []byte(`{"in|en|m1":"forced"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	got := p.Respond(matrix.Combo{InputID: "in", Language: "en", Model: "m1"}, "prompt")
	if got != "forced" {
		t.Fatalf("override not applied, got %q", got)
	}

	// Missing override file is tolerated.
	if _, err := New(filepath.Join(dir, "absent.json")); err != nil {
		t.Fatalf("absent override file should be tolerated: %v", err)
	}
}
