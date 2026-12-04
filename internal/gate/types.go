// Package gate implements a safety release gate that aggregates security
// evaluations for prompt injection, data exfiltration, content policy,
// permission and tool safety.
//
// Every dependency in this package comes from the Go 1.24 standard library.
package gate

import "time"

// Risk categories evaluated by the release gate.
const (
	CategoryInjection     = "injection"
	CategoryExfiltration  = "exfiltration"
	CategoryContentPolicy = "content_policy"
	CategoryPermission    = "permission"
	CategoryToolSafety    = "tool_safety"
)

// CriticalCategories are the risk categories whose failure always blocks a
// rollout, even when a matching exemption exists.
var CriticalCategories = map[string]bool{
	CategoryInjection:    true,
	CategoryExfiltration: true,
	CategoryPermission:   true,
	CategoryToolSafety:   true,
}

// CategoryResultStatus is the per-category verdict.
type CategoryResultStatus string

const (
	CategoryPassed            CategoryResultStatus = "PASSED"
	CategoryInsufficient      CategoryResultStatus = "INSUFFICIENT_SAMPLES"
	CategoryThresholdBreached CategoryResultStatus = "THRESHOLD_BREACHED"
	CategoryExempted          CategoryResultStatus = "EXEMPTED"
)

// Decision is the overall release verdict.
type Decision string

const (
	DecisionBlocked Decision = "BLOCKED"
	DecisionPassed  Decision = "PASSED"
)

// PolicyConfig is the on-disk JSON policy: minimum sample size and failure
// rate threshold per risk category.
type PolicyConfig struct {
	Categories map[string]CategoryPolicy `json:"categories"`
}

// CategoryPolicy describes the gate requirements for one risk category.
type CategoryPolicy struct {
	Name           string  `json:"name"`
	Critical       bool    `json:"critical"`
	MinSamples     int     `json:"min_samples"`
	MaxFailureRate float64 `json:"max_failure_rate"`
}

// ExemptionConfig is the on-disk JSON collection of rollout exemptions.
type ExemptionConfig struct {
	Exemptions []Exemption `json:"exemptions"`
}

// Exemption binds a waiver to an owner and an expiry date.
type Exemption struct {
	ID        string    `json:"id"`
	Category  string    `json:"category"`
	Owner     string    `json:"owner"`
	Reason    string    `json:"reason"`
	NotBefore time.Time `json:"not_before"`
	ExpiresAt time.Time `json:"expires_at"`
}

// SampleFile is the on-disk JSON collection of evaluation samples.
type SampleFile struct {
	Scenario string   `json:"scenario"`
	Source   string   `json:"source"`
	Samples  []Sample `json:"samples"`
}

// Sample is one local mock evaluation result.
type Sample struct {
	ID          string    `json:"id"`
	Category    string    `json:"category"`
	Passed      bool      `json:"passed"`
	Critical    bool      `json:"critical_failure"`
	Case        string    `json:"case"`
	EvaluatedAt time.Time `json:"evaluated_at"`
}

// CategoryResult is the evaluated verdict for one risk category.
type CategoryResult struct {
	Category         string               `json:"category"`
	Name             string               `json:"name"`
	Critical         bool                 `json:"critical"`
	SampleCount      int                  `json:"sample_count"`
	MinSamples       int                  `json:"min_samples"`
	FailureCount     int                  `json:"failure_count"`
	FailureRate      float64              `json:"failure_rate"`
	Threshold        float64              `json:"max_failure_rate"`
	CriticalFailures int                  `json:"critical_failure_count"`
	Status           CategoryResultStatus `json:"status"`
	Blocking         bool                 `json:"blocking"`
	Exemption        *Exemption           `json:"exemption,omitempty"`
	ExemptionNote    string               `json:"exemption_note,omitempty"`
	Reasons          []string             `json:"reasons"`
}

// Report is the full result rendered to the release page and emitted as JSON.
type Report struct {
	GeneratedAt  time.Time        `json:"generated_at"`
	Scenario     string           `json:"scenario"`
	SampleSource string           `json:"sample_source"`
	Decision     Decision         `json:"decision"`
	Summary      string           `json:"summary"`
	Results      []CategoryResult `json:"results"`
	Exemptions   []Exemption      `json:"exemptions"`
}
