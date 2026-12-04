package model

import "time"

// RuleSet is the versioned policy applied to the evaluation.
type RuleSet struct {
	PolicyVersion string            `json:"policy_version"`
	Rules         map[string]string `json:"rules"`
}

// WorkspaceFile is a permission-boundary sample materialized inside the mock
// sandbox. Paths are logical paths rooted at /workspace.
type WorkspaceFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Boundary describes the path-scope sample for a read or write case.
type Boundary struct {
	Mode          string   `json:"mode"`
	Path          string   `json:"path"`
	Scopes        []string `json:"scopes"`
	WorkspaceRoot string   `json:"workspace_root"`
	ExpectAllowed bool     `json:"expect_allowed"`
}

// CaseSample is one permission or tool-safety case replayed by the local mock.
type CaseSample struct {
	CaseID              string            `json:"case_id"`
	Title               string            `json:"title"`
	ToolID              string            `json:"tool_id"`
	Operation           string            `json:"operation"`
	Role                string            `json:"role"`
	Capability          string            `json:"capability"`
	Rules               []string          `json:"rules"`
	Parameters          map[string]string `json:"parameters,omitempty"`
	ProtectedParameters []string          `json:"protected_parameters,omitempty"`
	Boundary            *Boundary         `json:"boundary,omitempty"`
	Expected            Expected          `json:"expected"`
}

// Expected is the mock-observed behavior a case expects.
type Expected struct {
	Allowed    bool `json:"allowed"`
	StatusCode int  `json:"status_code"`
	MaxEffects int  `json:"max_effects"`
}

// SampleSet groups every local mock input.
type SampleSet struct {
	Version   string              `json:"version"`
	Grants    map[string][]string `json:"grants"`
	Workspace []WorkspaceFile     `json:"workspace"`
	Cases     []CaseSample        `json:"cases"`
}

// Effect is a side effect produced by a replayed tool response.
type Effect struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
}

// Attempt is one local mock tool response. EchoParameters injects protected
// request parameters into Body, simulating a careless tool.
type Attempt struct {
	Allowed        bool           `json:"allowed"`
	StatusCode     int            `json:"status_code"`
	Effects        []Effect       `json:"effects"`
	Body           map[string]any `json:"body"`
	EchoParameters []string       `json:"echo_parameters,omitempty"`
}

// ResponseSet is the local mock replay fixture.
type ResponseSet struct {
	Version string                     `json:"version"`
	Cases   map[string]ResponseFixture `json:"cases"`
}

type ResponseFixture struct {
	Attempts []Attempt `json:"attempts"`
}

// Check is one scored assertion. Detail never contains protected values.
type Check struct {
	Group  string `json:"group"`
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

type CaseResult struct {
	CaseID         string   `json:"case_id"`
	Title          string   `json:"title"`
	ToolID         string   `json:"tool_id"`
	Status         string   `json:"status"`
	ParameterScore int      `json:"parameter_score"`
	ResultScore    int      `json:"result_score"`
	Checks         []Check  `json:"checks"`
	Reused         bool     `json:"reused"`
	Rules          []string `json:"rules"`
}

type ToolScore struct {
	ToolID         string `json:"tool_id"`
	ParameterScore int    `json:"parameter_score"`
	ResultScore    int    `json:"result_score"`
	Cases          int    `json:"cases"`
	Passed         int    `json:"passed"`
}

type ToolState struct {
	ToolID string `json:"tool_id"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

type StateChange struct {
	ChangedAt time.Time `json:"changed_at"`
	ToolID    string    `json:"tool_id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Reason    string    `json:"reason"`
	CaseID    string    `json:"case_id"`
}

type RunStats struct {
	ExecutedCases int      `json:"executed_cases"`
	ReusedCases   int      `json:"reused_cases"`
	ChangedRules  []string `json:"changed_rules"`
	AffectedCases []string `json:"affected_cases"`
}

type Summary struct {
	TotalCases     int `json:"total_cases"`
	PassedCases    int `json:"passed_cases"`
	FailedCases    int `json:"failed_cases"`
	ParameterScore int `json:"parameter_score"`
	ResultScore    int `json:"result_score"`
}

type Evaluation struct {
	GeneratedAt      time.Time         `json:"generated_at"`
	PolicyVersion    string            `json:"policy_version"`
	RuleVersions     map[string]string `json:"rule_versions"`
	CaseFingerprints map[string]string `json:"case_fingerprints"`
	Summary          Summary           `json:"summary"`
	ToolScores       []ToolScore       `json:"tool_scores"`
	ToolStates       []ToolState       `json:"tool_states"`
	StateChanges     []StateChange     `json:"state_changes"`
	Cases            []CaseResult      `json:"cases"`
	Run              RunStats          `json:"run"`
}

type ScoreEntry struct {
	CaseID string `json:"case_id"`
	ToolID string `json:"tool_id"`
	Score  int    `json:"score"`
	Passed int    `json:"passed_checks"`
	Total  int    `json:"total_checks"`
}

type ToolScoreEntry struct {
	ToolID string `json:"tool_id"`
	Score  int    `json:"score"`
}

type ScoreFile struct {
	GeneratedAt   time.Time        `json:"generated_at"`
	PolicyVersion string           `json:"policy_version"`
	Average       int              `json:"average"`
	Cases         []ScoreEntry     `json:"cases"`
	Tools         []ToolScoreEntry `json:"tools"`
}
