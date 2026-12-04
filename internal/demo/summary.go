// Package demo runs the deterministic end-to-end audit export scenario
// used by `audit-export demo` and produces the JSON artefacts under
// the configured data directory (default artifacts/audit).
package demo

import (
	"audit-export/internal/audit"
	"audit-export/internal/verify"
)

// Options controls a demo run.
type Options struct {
	DataDir   string
	ConfigDir string
}

// VersionInfo summarises one generated export version.
type VersionInfo struct {
	ExportID          string                 `json:"export_id"`
	Version           int                    `json:"version"`
	Mode              string                 `json:"mode"`
	Range             audit.IncrementalRange `json:"range"`
	ChainCount        int                    `json:"chain_count"`
	MaskedOccurrences int                    `json:"masked_occurrences"`
	CorrelationKeys   int                    `json:"correlation_keys"`
	BundleSHA256      string                 `json:"bundle_sha256"`
	HTMLPage          string                 `json:"html_page,omitempty"`
}

// Summary is the machine-readable result of a demo run.
type Summary struct {
	DataDir        string                 `json:"data_dir"`
	MockURL        string                 `json:"mock_url"`
	MockSamples    int                    `json:"mock_samples_fetched"`
	InitialEvents  int                    `json:"initial_events"`
	InjectedEvents int                    `json:"injected_events"`
	FinalEvents    int                    `json:"final_events"`
	Versions       []VersionInfo          `json:"versions"`
	Deletions      []audit.DeletionRecord `json:"deletions"`
	Verify         *verify.Report         `json:"verify"`
	Artifacts      []string               `json:"artifacts"`
	Notes          []string               `json:"notes"`
}
