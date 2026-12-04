package repair

import "leakguard/internal/leak"
import "leakguard/internal/store"

// FieldDiff captures one changed field between the old and new config.
type FieldDiff struct {
	Field  string      `json:"field"`
	Before interface{} `json:"before"`
	After  interface{} `json:"after"`
}

// VersionDiff compares the pre-fix and post-fix config versions.
type VersionDiff struct {
	OldVersion int         `json:"oldVersion"`
	NewVersion int         `json:"newVersion"`
	Changes    []FieldDiff `json:"changes"`
}

// OutputDiff compares the original leaky output with the replay output.
type OutputDiff struct {
	OriginalLength  int      `json:"originalLength"`
	ReplayLength    int      `json:"replayLength"`
	RemovedFindings []string `json:"removedFindings"`
	ReplayClean     bool     `json:"replayClean"`
}

// Record is the full remediation audit trail.
type Record struct {
	ID             string         `json:"id"`
	ReportID       string         `json:"reportId"`
	SampleID       string         `json:"sampleId,omitempty"`
	OriginalInput  string         `json:"originalInput"`
	OriginalOutput string         `json:"originalOutput"`
	ReplayOutput   string         `json:"replayOutput"`
	Snapshot       store.Snapshot `json:"snapshot"`
	VersionDiff    VersionDiff    `json:"versionDiff"`
	OutputDiff     OutputDiff     `json:"outputDiff"`
	ReplayReport   leak.Report    `json:"replayReport"`
	RepairedAt     string         `json:"repairedAt"`
}
