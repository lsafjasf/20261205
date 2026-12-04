package matrix

import "testing"

func testMatrix() *Matrix {
	tmpl := Template{ID: "t1", Body: "Hello {{.name}} in {{.language}}", Version: 1}
	inputs := []InputSet{
		{ID: "in-a", Variables: map[string]string{"name": "Ada"}},
		{ID: "in-b", Variables: map[string]string{"name": "Lin"}},
	}
	m := &Matrix{
		Template:  tmpl,
		Inputs:    inputs,
		Languages: []string{"en", "fr"},
		Models:    []string{"m1", "m2"},
		Results:   []*Result{},
	}
	for _, c := range m.Combos() {
		in := m.InputByKey()[c.InputID]
		m.Results = append(m.Results, &Result{
			Combo:     c,
			Expected:  "ok",
			Status:    StatusPending,
			BasisHash: BasisHash(tmpl, in, c.Language, c.Model, "ok"),
		})
	}
	return m
}

func TestCombosCartesianProduct(t *testing.T) {
	m := testMatrix()
	if got := len(m.Combos()); got != 8 {
		t.Fatalf("expected 8 combos (2x2x2), got %d", got)
	}
	keys := map[string]bool{}
	for _, c := range m.Combos() {
		keys[c.Key()] = true
	}
	if !keys["in-a|en|m1"] || !keys["in-b|fr|m2"] {
		t.Fatalf("missing expected keys: %v", keys)
	}
}

func TestTemplateVariables(t *testing.T) {
	vars := TemplateVariables("{{.a}} text {{ .b }} and {{.a}} again")
	want := []string{"a", "b"}
	if len(vars) != 2 || vars[0] != want[0] || vars[1] != want[1] {
		t.Fatalf("got %v, want %v", vars, want)
	}
}

func TestCheckDetectsMissingVariableAndCoverage(t *testing.T) {
	m := testMatrix()
	if report := m.Check(); !report.OK {
		t.Fatalf("fresh matrix should pass checks: %+v", report.Issues)
	}

	// Remove a required variable -> blocking issue.
	delete(m.Inputs[0].Variables, "name")
	report := m.Check()
	if report.OK {
		t.Fatal("expected blocking failure for missing variable")
	}
	found := false
	for _, is := range report.Issues {
		if is.Kind == IssueMissingVar && is.Blocking {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected blocking missing_variable issue, got %+v", report.Issues)
	}

	// Restore variable, drop an expectation -> coverage gap.
	m.Inputs[0].Variables["name"] = "Ada"
	m.Results[0].Expected = "  "
	report = m.Check()
	if report.CoveredCombos != 7 {
		t.Fatalf("expected 7 covered combos, got %d", report.CoveredCombos)
	}
	for _, is := range report.Issues {
		if is.Kind == IssueNoExpect && is.Blocking {
			return
		}
	}
	t.Fatalf("expected blocking missing_expectation, got %+v", report.Issues)
}

func TestAffectedCombosAfterBasisChange(t *testing.T) {
	m := testMatrix()
	if affected := m.AffectedCombos(); len(affected) != 0 {
		t.Fatalf("fresh matrix should have no affected combos, got %v", affected)
	}

	// Bump the template version: every stored basis hash becomes stale.
	m.Template.Version = 2
	affected := m.AffectedCombos()
	if len(affected) != 8 {
		t.Fatalf("expected all 8 combos affected, got %d", len(affected))
	}
}

func TestBasisHashIsStableAndSensitive(t *testing.T) {
	in := InputSet{ID: "in", Variables: map[string]string{"name": "Ada"}}
	tmpl := Template{ID: "t", Body: "b", Version: 1}
	h1 := BasisHash(tmpl, in, "en", "m1", "ok")
	h2 := BasisHash(tmpl, in, "en", "m1", "ok")
	if h1 != h2 || len(h1) != 64 {
		t.Fatalf("hash should be stable hex sha256, got %q %q", h1, h2)
	}
	h3 := BasisHash(tmpl, in, "fr", "m1", "ok")
	if h1 == h3 {
		t.Fatal("hash must change when language changes")
	}
	h4 := BasisHash(tmpl, in, "en", "m1", "different")
	if h1 == h4 {
		t.Fatal("hash must change when expected output changes")
	}
}

func TestRenderVarsInjectsSystemLanguage(t *testing.T) {
	in := InputSet{ID: "in", Variables: map[string]string{"name": "Ada"}}
	vars := RenderVars(in, Combo{InputID: "in", Language: "fr", Model: "m"})
	if vars["language"] != "fr" || vars["name"] != "Ada" {
		t.Fatalf("unexpected render vars: %v", vars)
	}
}
