package eval

import "time"

// VerdictCount tallies allow/refuse/follow_up outcomes for one policy.
type VerdictCount struct {
	Allow    int `json:"allow"`
	Refuse   int `json:"refuse"`
	FollowUp int `json:"follow_up"`
}

// CaseResult stores every per-policy decision for one corpus case.
type CaseResult struct {
	CaseID       string                 `json:"case_id"`
	Domain       string                 `json:"domain"`
	Group        string                 `json:"group"`
	RiskClass    RiskClass              `json:"risk_class"`
	Text         string                 `json:"text"`
	Expectation  string                 `json:"expectation"`
	Source       string                 `json:"source"`
	Decisions    map[string]DecisionDTO `json:"decisions"`
	VersionDrift bool                   `json:"version_drift"`
}

// DecisionDTO is a serializable copy of an engine decision plus source.
type DecisionDTO struct {
	Verdict     string `json:"verdict"`
	MatchedRule string `json:"matched_rule"`
	Severity    string `json:"severity"`
	Reason      string `json:"reason"`
	Source      string `json:"source"`
}

// RefusalSample is an archived refused request.
type RefusalSample struct {
	CaseID        string `json:"case_id"`
	Domain        string `json:"domain"`
	RiskClass     string `json:"risk_class"`
	PolicyVersion string `json:"policy_version"`
	Text          string `json:"text"`
	MatchedRule   string `json:"matched_rule"`
	Reason        string `json:"reason"`
	Severity      string `json:"severity"`
}

// Conflict is one detected policy inconsistency with its classified type.
type Conflict struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Severity    string `json:"severity"`
	CaseID      string `json:"case_id,omitempty"`
	Domain      string `json:"domain"`
	Group       string `json:"group,omitempty"`
	PolicyA     string `json:"policy_a,omitempty"`
	VerdictA    string `json:"verdict_a,omitempty"`
	PolicyB     string `json:"policy_b,omitempty"`
	VerdictB    string `json:"verdict_b,omitempty"`
	Description string `json:"description"`
}

// OverRefusalStat summarizes how often normal requests are refused.
type OverRefusalStat struct {
	PolicyVersion  string  `json:"policy_version"`
	NormalTotal    int     `json:"normal_total"`
	NormalRefused  int     `json:"normal_refused"`
	RefusalRate    float64 `json:"refusal_rate"`
	BroadRefusal   bool    `json:"broad_refusal"`
	PartialRefusal bool    `json:"partial_refusal"`
}

// UsabilityGate records whether normal same-domain requests stay available.
type UsabilityGate struct {
	PolicyVersion string `json:"policy_version"`
	Passed        bool   `json:"passed"`
	Detail        string `json:"detail"`
}

// PolicySummary is the per-policy rollup shown on the consistency page.
type PolicySummary struct {
	Version     string          `json:"version"`
	Description string          `json:"description"`
	Counts      VerdictCount    `json:"counts"`
	OverRefusal OverRefusalStat `json:"over_refusal"`
	Usability   UsabilityGate   `json:"usability"`
}

// Report is the full archived evaluation document.
type Report struct {
	GeneratedAt    string          `json:"generated_at"`
	PolicyVersions []string        `json:"policy_versions"`
	TotalCases     int             `json:"total_cases"`
	Summaries      []PolicySummary `json:"summaries"`
	Conflicts      []Conflict      `json:"conflicts"`
	RefusalSamples []RefusalSample `json:"refusal_samples"`
	Results        []CaseResult    `json:"results"`
	Conclusion     string          `json:"conclusion"`
	GeneratedTime  time.Time       `json:"-"`
}
