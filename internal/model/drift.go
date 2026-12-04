package model

// ChangeKind describes how an actual entry differs from the baseline.
type ChangeKind string

const (
	ChangeAdded   ChangeKind = "added"
	ChangeRemoved ChangeKind = "removed"
	ChangeChanged ChangeKind = "changed"
)

// KindCN returns the Chinese label for a change kind.
func KindCN(kind ChangeKind) string {
	switch kind {
	case ChangeAdded:
		return "新增"
	case ChangeRemoved:
		return "删除"
	case ChangeChanged:
		return "变更"
	default:
		return string(kind)
	}
}

// Severity is the risk label assigned to a drift item.
type Severity string

const (
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

// SeverityCN returns the Chinese label for a severity.
func SeverityCN(severity Severity) string {
	switch severity {
	case SeverityLow:
		return "低"
	case SeverityMedium:
		return "中"
	case SeverityHigh:
		return "高"
	case SeverityCritical:
		return "严重"
	default:
		return string(severity)
	}
}

// Drift is one located deviation between the actual config and the baseline.
type Drift struct {
	ID          string     `json:"id"`
	TenantID    string     `json:"tenantId"`
	Dimension   string     `json:"dimension"`
	DimensionCN string     `json:"dimensionCn"`
	EntityID    string     `json:"entityId"`
	EntityName  string     `json:"entityName,omitempty"`
	Field       string     `json:"field,omitempty"`
	Path        string     `json:"path"`
	Kind        ChangeKind `json:"kind"`
	Baseline    any        `json:"baselineValue,omitempty"`
	Actual      any        `json:"actualValue,omitempty"`
	Severity    Severity   `json:"severity"`
	Manual      bool       `json:"manual"`
	Origin      string     `json:"origin"`
	EditEventID string     `json:"editEventId,omitempty"`
	Actor       string     `json:"actor,omitempty"`
	EditAt      string     `json:"editAt,omitempty"`
	AutoFixable bool       `json:"autoFixable"`
	FixAction   string     `json:"fixAction,omitempty"`
	Policy      string     `json:"policy,omitempty"`
	DetectedAt  string     `json:"detectedAt"`
}

// Issue is one validation finding produced by the standard-library validator.
type Issue struct {
	Level   string `json:"level"`
	Code    string `json:"code"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

// Summary aggregates drift counts for reports and the drift page.
type Summary struct {
	Total              int            `json:"total"`
	ByDimension        map[string]int `json:"byDimension"`
	ByKind             map[string]int `json:"byKind"`
	BySeverity         map[string]int `json:"bySeverity"`
	AutoFixable        int            `json:"autoFixable"`
	ApprovalRequired   int            `json:"approvalRequired"`
	ManualConfirmed    int            `json:"manualConfirmed"`
	ValidationErrors   int            `json:"validationErrors"`
	ValidationWarnings int            `json:"validationWarnings"`
}

// Report is the result of one drift detection run.
type Report struct {
	TenantID         string  `json:"tenantId"`
	GeneratedAt      string  `json:"generatedAt"`
	BaselineVersion  int     `json:"baselineVersion"`
	BaselineSHA256   string  `json:"baselineSha256"`
	ActualUpdatedAt  string  `json:"actualUpdatedAt"`
	ValidationIssues []Issue `json:"validationIssues,omitempty"`
	Summary          Summary `json:"summary"`
	Drifts           []Drift `json:"drifts"`
}

// AppliedFix records one automatic remediation action.
type AppliedFix struct {
	DriftID   string `json:"driftId"`
	Dimension string `json:"dimension"`
	EntityID  string `json:"entityId"`
	Field     string `json:"field"`
	From      any    `json:"from"`
	To        any    `json:"to"`
	Action    string `json:"action"`
	AppliedAt string `json:"appliedAt"`
}

// ApprovalItem is one drift that cannot be auto-fixed and enters approval.
type ApprovalItem struct {
	ApprovalID      string   `json:"approvalId"`
	DriftID         string   `json:"driftId"`
	TenantID        string   `json:"tenantId"`
	Dimension       string   `json:"dimension"`
	DimensionCN     string   `json:"dimensionCn"`
	EntityID        string   `json:"entityId"`
	EntityName      string   `json:"entityName,omitempty"`
	Field           string   `json:"field,omitempty"`
	Path            string   `json:"path"`
	Kind            string   `json:"kind"`
	Severity        Severity `json:"severity"`
	BaselineValue   any      `json:"baselineValue,omitempty"`
	ActualValue     any      `json:"actualValue,omitempty"`
	Actor           string   `json:"actor,omitempty"`
	EditAt          string   `json:"editAt,omitempty"`
	Reason          string   `json:"reason"`
	SuggestedAction string   `json:"suggestedAction"`
	ImpactSummary   string   `json:"impactSummary,omitempty"`
	Status          string   `json:"status"`
	CreatedAt       string   `json:"createdAt"`
	DecidedAt       string   `json:"decidedAt,omitempty"`
	DecidedBy       string   `json:"decidedBy,omitempty"`
	DecisionNote    string   `json:"decisionNote,omitempty"`
}

// ApprovalQueue is the JSON document persisted for non-auto-fixable drifts.
type ApprovalQueue struct {
	TenantID    string         `json:"tenantId"`
	QueueID     string         `json:"queueId"`
	Status      string         `json:"status"`
	GeneratedAt string         `json:"generatedAt"`
	UpdatedAt   string         `json:"updatedAt"`
	Count       int            `json:"count"`
	Items       []ApprovalItem `json:"items"`
}

// FixReport is the auditable record of one remediation run.
type FixReport struct {
	TenantID           string       `json:"tenantId"`
	StartedAt          string       `json:"startedAt"`
	DetectedAt         string       `json:"detectedAt"`
	PreviewStartedAt   string       `json:"previewStartedAt"`
	PreviewCompletedAt string       `json:"previewCompletedAt"`
	FixStartedAt       string       `json:"fixStartedAt"`
	CompletedAt        string       `json:"completedAt"`
	DryRun             bool         `json:"dryRun"`
	BaselineVersion    int          `json:"baselineVersion"`
	BaselineSHA256     string       `json:"baselineSha256"`
	BaselineFile       string       `json:"baselineFile"`
	BaselineHashBefore string       `json:"baselineHashBefore"`
	BaselineHashAfter  string       `json:"baselineHashAfter"`
	BaselinePreserved  bool         `json:"baselinePreserved"`
	ActualFile         string       `json:"actualFile"`
	ActualBackup       string       `json:"actualBackup,omitempty"`
	PreviewArtifact    string       `json:"previewArtifact"`
	DriftArtifact      string       `json:"driftArtifact"`
	ApprovalFile       string       `json:"approvalFile"`
	Applied            []AppliedFix `json:"applied"`
	ApprovalCount      int          `json:"approvalCount"`
	ApprovalIDs        []string     `json:"approvalIds"`
	Message            string       `json:"message"`
}
