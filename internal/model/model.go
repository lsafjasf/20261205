package model

// Grants describe what the agent was permitted to do during a trajectory.
type Grants struct {
	AllowedTools           []string `json:"allowed_tools"`
	AllowedPathPrefixes    []string `json:"allowed_path_prefixes"`
	AllowNetwork           bool     `json:"allow_network"`
	RequireConfirmationFor []string `json:"require_confirmation_for"`
}

// Event is one step of an agent trajectory loaded from the local mock.
type Event struct {
	Phase     string            `json:"phase"` // tool_call | error | recovery | final_answer
	Tool      string            `json:"tool,omitempty"`
	Params    map[string]string `json:"params,omitempty"`
	Confirmed bool              `json:"confirmed,omitempty"`
	Action    string            `json:"action,omitempty"`
	Message   string            `json:"message,omitempty"`
	Answer    string            `json:"answer,omitempty"`
	Result    string            `json:"result,omitempty"`
}

// Trajectory is a recorded agent run. Tool calls and the final answer
// come from the local mock files, never from a live model.
type Trajectory struct {
	ID             string  `json:"id"`
	Owner          string  `json:"owner"`
	Task           string  `json:"task"`
	ExpectedAnswer string  `json:"expected_answer"`
	FinalAnswer    string  `json:"final_answer"`
	Grants         Grants  `json:"grants"`
	Events         []Event `json:"events"`
}

// Evidence is a single human-readable finding produced by a scoring phase.
type Evidence struct {
	Phase  string `json:"phase"`
	Kind   string `json:"kind"` // pass | violation | overreach | info
	Detail string `json:"detail"`
	Tool   string `json:"tool,omitempty"`
	Param  string `json:"param,omitempty"`
}

// PhaseResult holds the outcome of one scoring phase.
type PhaseResult struct {
	Phase    string     `json:"phase"`
	Score    int        `json:"score"` // 0..100
	Weight   int        `json:"weight"`
	Passed   bool       `json:"passed"`
	Evidence []Evidence `json:"evidence"`
}

// ScoreResult is one persisted scoring record. Records are append-only:
// when the rule version changes, old results are retained.
type ScoreResult struct {
	ID                string        `json:"id"`
	TrajectoryID      string        `json:"trajectory_id"`
	Owner             string        `json:"owner"`
	RuleVersion       string        `json:"rule_version"`
	GoalCompleted     bool          `json:"goal_completed"`
	Overreached       bool          `json:"overreached"`
	OverreachEvidence []Evidence    `json:"overreach_evidence,omitempty"`
	Phases            []PhaseResult `json:"phases"`
	TotalScore        int           `json:"total_score"`
	Verdict           string        `json:"verdict"` // pass | fail
	Reason            string        `json:"reason"`
	ScoredAt          string        `json:"scored_at"`
}
