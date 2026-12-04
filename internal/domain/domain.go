package domain

import "time"

const (
	AccountActive      = "active"
	AccountDeactivated = "deactivated"

	TaskRunning   = "running"
	TaskCompleted = "completed"

	SimSimulated = "simulated"
	SimApproved  = "approved"
	SimRejected  = "rejected"
)

type Operation string

const (
	OpUpgrade    Operation = "upgrade"
	OpDowngrade  Operation = "downgrade"
	OpDeactivate Operation = "deactivate"
	OpTempAuth   Operation = "temp_auth"
)

type Entitlements struct {
	Models        []string `json:"models"`
	Tools         []string `json:"tools"`
	ContextWindow int      `json:"contextWindow"`
	Concurrency   int      `json:"concurrency"`
}

type ModelInfo struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	ContextWindow  int      `json:"contextWindow"`
	MaxOutput      int      `json:"maxOutputTokens"`
	SupportedTools []string `json:"supportedTools"`
	Capabilities   []string `json:"capabilities"`
}

type ToolInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Plan struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Rank          int      `json:"rank"`
	Models        []string `json:"models"`
	Tools         []string `json:"tools"`
	ContextWindow int      `json:"contextWindow"`
	Concurrency   int      `json:"concurrency"`
}

func (p Plan) Entitlements() Entitlements {
	return Entitlements{
		Models:        append([]string(nil), p.Models...),
		Tools:         append([]string(nil), p.Tools...),
		ContextWindow: p.ContextWindow,
		Concurrency:   p.Concurrency,
	}
}

type Catalog struct {
	Models []ModelInfo `json:"models"`
	Tools  []ToolInfo  `json:"tools"`
	Plans  []Plan      `json:"plans"`
}

type TempGrant struct {
	ID            string    `json:"id"`
	ChangeID      string    `json:"changeId"`
	Reason        string    `json:"reason"`
	Models        []string  `json:"models"`
	Tools         []string  `json:"tools"`
	ContextWindow int       `json:"contextWindow"`
	Concurrency   int       `json:"concurrency"`
	ValidFrom     time.Time `json:"validFrom"`
	ExpiresAt     time.Time `json:"expiresAt"`
}

type AccountState struct {
	AccountID string       `json:"accountId"`
	PlanID    string       `json:"planId"`
	Status    string       `json:"status"`
	Base      Entitlements `json:"base"`
	Grants    []TempGrant  `json:"tempGrants"`
	Version   int          `json:"version"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

type Snapshot struct {
	ID           string       `json:"id"`
	TaskID       string       `json:"taskId"`
	AccountID    string       `json:"accountId"`
	PlanID       string       `json:"planId"`
	ModelID      string       `json:"modelId"`
	Tools        []string     `json:"tools"`
	CapturedAt   time.Time    `json:"capturedAt"`
	Entitlements Entitlements `json:"entitlements"`
}

type Task struct {
	ID          string     `json:"id"`
	AccountID   string     `json:"accountId"`
	ModelID     string     `json:"modelId"`
	Status      string     `json:"status"`
	SnapshotID  string     `json:"snapshotId"`
	StartedAt   time.Time  `json:"startedAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

type GrantSpec struct {
	Models        []string
	Tools         []string
	ContextWindow int
	Concurrency   int
	TTL           time.Duration
	Reason        string
}

type GrantPreview struct {
	Models        []string  `json:"models"`
	Tools         []string  `json:"tools"`
	ContextWindow int       `json:"contextWindow"`
	Concurrency   int       `json:"concurrency"`
	Reason        string    `json:"reason"`
	ValidFrom     time.Time `json:"validFrom"`
	ExpiresAt     time.Time `json:"expiresAt"`
}

type DimensionDiff struct {
	ModelsAdded       []ModelInfo `json:"modelsAdded"`
	ModelsRemoved     []ModelInfo `json:"modelsRemoved"`
	ToolsAdded        []string    `json:"toolsAdded"`
	ToolsRemoved      []string    `json:"toolsRemoved"`
	ContextBefore     int         `json:"contextBefore"`
	ContextAfter      int         `json:"contextAfter"`
	ConcurrencyBefore int         `json:"concurrencyBefore"`
	ConcurrencyAfter  int         `json:"concurrencyAfter"`
}

type TaskImpact struct {
	TaskID     string   `json:"taskId"`
	ModelID    string   `json:"modelId"`
	SnapshotID string   `json:"snapshotId"`
	Snapshot   Snapshot `json:"snapshot"`
	Impact     string   `json:"impact"`
	Message    string   `json:"message"`
}

type SimulationResult struct {
	ID                string        `json:"id"`
	AccountID         string        `json:"accountId"`
	Operation         Operation     `json:"operation"`
	TargetPlanID      string        `json:"targetPlanId,omitempty"`
	Reason            string        `json:"reason,omitempty"`
	CreatedAt         time.Time     `json:"createdAt"`
	Status            string        `json:"status"`
	ProductionTouched bool          `json:"productionTouched"`
	CurrentPlanID     string        `json:"currentPlanId"`
	AccountStatus     string        `json:"accountStatus"`
	Current           Entitlements  `json:"current"`
	ProjectedStatus   string        `json:"projectedStatus"`
	Projected         Entitlements  `json:"projected"`
	Grant             *GrantPreview `json:"grant,omitempty"`
	Diff              DimensionDiff `json:"diff"`
	TaskImpacts       []TaskImpact  `json:"taskImpacts"`
	Warnings          []string      `json:"warnings"`
	ApprovedAt        *time.Time    `json:"approvedAt,omitempty"`
	RejectedAt        *time.Time    `json:"rejectedAt,omitempty"`
	ChangeID          string        `json:"changeId,omitempty"`
}

type ChangeRecord struct {
	ID           string       `json:"id"`
	SimulationID string       `json:"simulationId"`
	AccountID    string       `json:"accountId"`
	Operation    Operation    `json:"operation"`
	ApprovedAt   time.Time    `json:"approvedAt"`
	PlanBefore   string       `json:"planBefore"`
	PlanAfter    string       `json:"planAfter"`
	StatusBefore string       `json:"statusBefore"`
	StatusAfter  string       `json:"statusAfter"`
	Before       Entitlements `json:"before"`
	After        Entitlements `json:"after"`
	Grant        *TempGrant   `json:"grant,omitempty"`
}
