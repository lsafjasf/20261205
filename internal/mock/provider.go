// Package mock supplies deterministic local responses for every scenario
// combination, so no external model endpoint is ever contacted.
package mock

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/template"

	"promptmatrix/internal/matrix"
)

// Provider renders prompts and returns deterministic responses locally.
type Provider struct {
	overrides map[string]string
}

// New builds a provider. overrideFile may be empty; when present it is a JSON
// map of combination key -> forced response, useful for reproducing failures.
func New(overrideFile string) (*Provider, error) {
	p := &Provider{overrides: map[string]string{}}
	if overrideFile == "" {
		return p, nil
	}
	data, err := os.ReadFile(overrideFile)
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read mock overrides: %w", err)
	}
	if err := json.Unmarshal(data, &p.overrides); err != nil {
		return nil, fmt.Errorf("parse mock overrides: %w", err)
	}
	return p, nil
}

// NewFromMap builds a provider with in-memory overrides (used by package
// verification, where overrides come from the zip rather than disk).
func NewFromMap(overrides map[string]string) *Provider {
	if overrides == nil {
		overrides = map[string]string{}
	}
	return &Provider{overrides: overrides}
}

// Render executes the template body against the input variables.
func (p *Provider) Render(body string, vars map[string]string) (string, error) {
	tmpl, err := template.New("prompt").Option("missingkey=error").Parse(body)
	if err != nil {
		return "", fmt.Errorf("parse template: %w", err)
	}
	var sb strings.Builder
	if err := tmpl.Execute(&sb, vars); err != nil {
		return "", fmt.Errorf("render template: %w", err)
	}
	return sb.String(), nil
}

// Respond returns the mock response for one combination. It never performs
// network I/O and always yields the same output for the same inputs.
func (p *Provider) Respond(c matrix.Combo, prompt string) string {
	if forced, ok := p.overrides[c.Key()]; ok {
		return forced
	}
	return fmt.Sprintf(
		"[mock:%s|%s|%s] %s",
		c.Model, c.Language, c.InputID, strings.TrimSpace(prompt),
	)
}
