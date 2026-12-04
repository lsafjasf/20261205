package store

import "time"

// ConfigVersion is the protected configuration whose changes are snapshotted.
type ConfigVersion struct {
	Version        int               `json:"version"`
	PromptVersion  string            `json:"promptVersion"`
	TemplateDigest string            `json:"templateDigest"`
	ToolKeys       map[string]string `json:"toolKeys"`
	UpdatedAt      string            `json:"updatedAt"`
	Note           string            `json:"note,omitempty"`
}

// Snapshot freezes the OLD config version and OLD trigger input before a
// remediation replay, so the exact pre-fix state can always be reconstructed.
type Snapshot struct {
	ID           string        `json:"id"`
	ReportID     string        `json:"reportId"`
	SampleID     string        `json:"sampleId,omitempty"`
	CreatedAt    string        `json:"createdAt"`
	Reason       string        `json:"reason"`
	OldConfig    ConfigVersion `json:"oldConfig"`
	OldTrigger   TriggerInput  `json:"oldTrigger"`
	SnapshotFile string        `json:"snapshotFile"`
}

// TriggerInput records the exact model input that produced a leak.
type TriggerInput struct {
	Input  string `json:"input"`
	Output string `json:"output"`
}

// ReportRecord persists a detector report plus a locator for its leak page.
type ReportRecord struct {
	ID        string `json:"id"`
	Leak      bool   `json:"leak"`
	PagePath  string `json:"pagePath"`
	JSONPath  string `json:"jsonPath"`
	CreatedAt string `json:"createdAt"`
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }
