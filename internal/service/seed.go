package service

import (
	"promptmatrix/internal/matrix"
	"promptmatrix/internal/mock"
	"promptmatrix/internal/store"
)

// SeedIfEmpty writes the demo matrix and an initial version snapshot when the
// data directory has no matrix document yet.
func (s *Service) SeedIfEmpty() error {
	s.Store.Lock()
	defer s.Store.Unlock()

	m, err := s.Store.LoadMatrix()
	if err != nil {
		return err
	}
	if len(m.Results) > 0 || m.Template.ID != "" {
		return nil
	}
	seeded := SeedMatrix(s.Mock)
	seeded.UpdatedAt = s.stamp()
	if err := s.Store.SaveMatrix(seeded); err != nil {
		return err
	}
	if _, err := s.Store.SaveVersion(1, store.ActionSampleUpdate+": initial seed", seeded); err != nil {
		return err
	}
	return s.Store.AppendEvent(store.Event{
		At:      s.now(),
		Action:  store.ActionSampleUpdate,
		Actor:   "system",
		Detail:  "initial seeded matrix",
		Version: 1,
	})
}

// SeedMatrix builds the demo document: one template, two input groups, two
// languages and two models, yielding eight scenario combinations.
func SeedMatrix(provider *mock.Provider) *matrix.Matrix {
	tmpl := matrix.Template{
		ID:      "greeting-prompt",
		Body:    "Translate to {{.language}}: {{.greeting}} (tone: {{.tone}})",
		Version: 1,
	}
	inputs := []matrix.InputSet{
		{ID: "formal", Variables: map[string]string{
			"greeting": "Good morning, welcome to the platform.",
			"tone":     "formal",
		}},
		{ID: "casual", Variables: map[string]string{
			"greeting": "Hey, welcome aboard!",
			"tone":     "casual",
		}},
	}
	languages := []string{"en", "fr"}
	models := []string{"mini-a", "pro-b"}

	m := &matrix.Matrix{
		Template: tmpl, Inputs: inputs, Languages: languages, Models: models,
		Results: []*matrix.Result{},
	}
	for _, c := range m.Combos() {
		in := m.InputByKey()[c.InputID]
		prompt, _ := provider.Render(tmpl.Body, matrix.RenderVars(in, c))
		expected := provider.Respond(c, prompt)
		m.Results = append(m.Results, &matrix.Result{
			Combo:     c,
			Expected:  expected,
			Status:    matrix.StatusPending,
			BasisHash: matrix.BasisHash(tmpl, in, c.Language, c.Model, expected),
		})
	}

	// Deliberately break one expectation so the first run demonstrates a
	// failing combination that a human can inspect and confirm.
	m.Results[3].Expected = "deliberately-wrong-expected-value"
	bad := m.Results[3]
	bad.BasisHash = matrix.BasisHash(tmpl, m.InputByKey()[bad.Combo.InputID],
		bad.Combo.Language, bad.Combo.Model, bad.Expected)
	return m
}
