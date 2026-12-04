package domain

import "time"

const (
	KindPrompt      = "prompt"
	KindTool        = "tool"
	KindEval        = "eval"
	KindApplication = "application"
)

const (
	ModelActive   = "active"
	ModelRetiring = "retiring"
	ModelRetired  = "retired"
)

const (
	MigrationUnmigrated = "unmigrated"
	MigrationMigrated   = "migrated"
)

const (
	BatchDraft      = "draft"
	BatchRunning    = "running"
	BatchPaused     = "paused"
	BatchRolledBack = "rolled_back"
	BatchVerified   = "verified"
)

// MockCapabilityProfile lets the local probe endpoint produce deterministic
// capability answers without changing the model's declared capability set.
type MockCapabilityProfile struct {
	Status              string   `json:"status,omitempty"`
	Capabilities        []string `json:"capabilities,omitempty"`
	UnknownCapabilities []string `json:"unknown_capabilities,omitempty"`
	LatencyMS           int      `json:"latency_ms,omitempty"`
}

type Model struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	Provider       string                 `json:"provider"`
	Family         string                 `json:"family,omitempty"`
	RetirementDate string                 `json:"retirement_date"`
	Status         string                 `json:"status"`
	Capabilities   []string               `json:"capabilities,omitempty"`
	Mock           *MockCapabilityProfile `json:"mock,omitempty"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at"`
}

type Dependency struct {
	ID                   string    `json:"id"`
	Kind                 string    `json:"kind"`
	Name                 string    `json:"name"`
	Description          string    `json:"description,omitempty"`
	ModelID              string    `json:"model_id"`
	TargetModelID        string    `json:"target_model_id"`
	RequiredCapabilities []string  `json:"required_capabilities,omitempty"`
	BatchID              string    `json:"batch_id,omitempty"`
	MigrationState       string    `json:"migration_state"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// DependencyBaseline preserves the old serving values needed to roll a batch
// back without inferring them from a later state.
type DependencyBaseline struct {
	DependencyID   string `json:"dependency_id"`
	ModelID        string `json:"model_id"`
	MigrationState string `json:"migration_state"`
	BatchID        string `json:"batch_id,omitempty"`
}

type Batch struct {
	ID            string               `json:"id"`
	Name          string               `json:"name"`
	FromModelID   string               `json:"from_model_id"`
	ToModelID     string               `json:"to_model_id"`
	State         string               `json:"state"`
	DependencyIDs []string             `json:"dependency_ids"`
	Baseline      []DependencyBaseline `json:"baseline"`
	CreatedAt     time.Time            `json:"created_at"`
	UpdatedAt     time.Time            `json:"updated_at"`
	StartedAt     *time.Time           `json:"started_at,omitempty"`
	PausedAt      *time.Time           `json:"paused_at,omitempty"`
	RolledBackAt  *time.Time           `json:"rolled_back_at,omitempty"`
	VerifiedAt    *time.Time           `json:"verified_at,omitempty"`
}

type SnapshotRef struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Subject   string    `json:"subject"`
	File      string    `json:"file"`
	CreatedAt time.Time `json:"created_at"`
}

type State struct {
	Models        []Model       `json:"models"`
	Dependencies  []Dependency  `json:"dependencies"`
	Batches       []Batch       `json:"batches"`
	SnapshotIndex []SnapshotRef `json:"snapshot_index,omitempty"`
	UpdatedAt     time.Time     `json:"updated_at"`
}

type ProbeResult struct {
	ModelID             string    `json:"model_id"`
	Status              string    `json:"status"`
	Capabilities        []string  `json:"capabilities"`
	UnknownCapabilities []string  `json:"unknown_capabilities,omitempty"`
	Source              string    `json:"source"`
	ProbedAt            time.Time `json:"probed_at"`
}
