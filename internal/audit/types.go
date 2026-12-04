// Package audit defines the domain model for the operation audit export
// service: the four event kinds (model, retrieval, tool, permission),
// call-chain aggregation, export versions/ranges, masking reports and
// deletion records. It has no dependencies beyond the Go standard library.
package audit

import "time"

// Kind identifies the source category of an audit event.
type Kind string

const (
	KindModel      Kind = "model"      // 模型调用事件
	KindRetrieval  Kind = "retrieval"  // 检索事件
	KindTool       Kind = "tool"       // 工具调用事件
	KindPermission Kind = "permission" // 权限校验事件
)

// AllKinds lists every supported event kind in canonical order.
func AllKinds() []Kind {
	return []Kind{KindModel, KindRetrieval, KindTool, KindPermission}
}

// Valid reports whether k is one of the four supported kinds.
func (k Kind) Valid() bool {
	for _, candidate := range AllKinds() {
		if k == candidate {
			return true
		}
	}
	return false
}

// Actor is the principal that initiated or was checked by an event.
// Email/Phone are sensitive and are masked on export.
type Actor struct {
	UserID string `json:"user_id"`
	Role   string `json:"role,omitempty"`
	Email  string `json:"email,omitempty"`
	Phone  string `json:"phone,omitempty"`
}

// Event is one immutable-ish audit record belonging to a call chain
// (TraceID). Seq is the monotonic commit sequence assigned by the store
// and is the authoritative incremental watermark.
type Event struct {
	Seq        int64          `json:"seq"`
	EventID    string         `json:"event_id"`
	TraceID    string         `json:"trace_id"`
	Kind       Kind           `json:"kind"`
	Timestamp  time.Time      `json:"ts"`
	Actor      Actor          `json:"actor"`
	Status     string         `json:"status"`
	DurationMS int64          `json:"duration_ms,omitempty"`
	Payload    map[string]any `json:"payload,omitempty"`
	Tags       []string       `json:"tags,omitempty"`
}

// ActorRef identifies the caller that requested an export/deletion.
type ActorRef struct {
	ID   string `json:"id"`
	Role string `json:"role"`
}

// Watermark is the point-in-time sequence snapshot used by an export.
type Watermark struct {
	ThroughSeq int64     `json:"through_seq"`
	ThroughTS  time.Time `json:"through_ts"`
	EventCount int       `json:"event_count"`
}

// IncrementalRange records exactly which event sequence range an export
// version covers. Seq bounds are half-open on the left and closed on
// the right: (AfterSeq, ThroughSeq].
type IncrementalRange struct {
	Mode         string    `json:"mode"`
	BaseVersion  int       `json:"base_version,omitempty"`
	BaseExportID string    `json:"base_export_id,omitempty"`
	AfterSeq     int64     `json:"after_seq"`
	ThroughSeq   int64     `json:"through_seq"`
	AfterTS      time.Time `json:"after_ts,omitempty"`
	ThroughTS    time.Time `json:"through_ts"`
	EventIDs     []string  `json:"event_ids,omitempty"`
	EventCount   int       `json:"event_count"`
}

// CorrelationRef points at one occurrence of a correlated sensitive value.
type CorrelationRef struct {
	TraceID string `json:"trace_id"`
	EventID string `json:"event_id"`
	Kind    Kind   `json:"kind"`
}

// CorrelationKey groups all occurrences that share one deterministic
// hash for one sensitive field. The hash is the link that survives
// masking of the raw value.
type CorrelationKey struct {
	Hash        string           `json:"hash"`
	Field       string           `json:"field"`
	Display     string           `json:"display,omitempty"`
	Occurrences []CorrelationRef `json:"occurrences"`
}

// MaskedFieldStat summarises masking for one configured field name.
type MaskedFieldStat struct {
	Field       string `json:"field"`
	Strategy    string `json:"strategy"`
	Occurrences int    `json:"occurrences"`
}

// MaskingReport is persisted inside every export manifest and records
// which fields were masked and the hash correlation groups.
type MaskingReport struct {
	Enabled           bool              `json:"enabled"`
	PolicyFile        string            `json:"policy_file"`
	HashAlgorithm     string            `json:"hash_algorithm"`
	SaltFingerprint   string            `json:"salt_fingerprint"`
	MaskedFieldNames  []string          `json:"masked_field_names"`
	Fields            []MaskedFieldStat `json:"fields"`
	MaskedOccurrences int               `json:"masked_occurrences"`
	CorrelationKeys   []CorrelationKey  `json:"correlation_keys"`
}

// AnomalySample is a curated exception-event correlation sample. The
// samples are produced by the local mock; the chain aggregator computes
// the live correlations and the page presents both.
type AnomalySample struct {
	SampleID     string   `json:"sample_id"`
	Title        string   `json:"title"`
	TraceID      string   `json:"trace_id"`
	AnomalyType  string   `json:"anomaly_type"`
	Severity     string   `json:"severity"`
	LinkedEvents []string `json:"linked_event_ids"`
	SignalKinds  []Kind   `json:"signal_kinds"`
	Note         string   `json:"note"`
	Source       string   `json:"source"`
}

// ChainSummary is the per-call-chain aggregation shown on the audit page
// and stored in export bundles. Events are already masked.
type ChainSummary struct {
	TraceID        string           `json:"trace_id"`
	StartTS        time.Time        `json:"start_ts"`
	EndTS          time.Time        `json:"end_ts"`
	EventCount     int              `json:"event_count"`
	Kinds          map[Kind]int     `json:"kinds"`
	Statuses       map[string]int   `json:"statuses"`
	HasAnomaly     bool             `json:"has_anomaly"`
	AnomalyKinds   []string         `json:"anomaly_kinds"`
	Events         []MaskedEvent    `json:"events"`
	Correlations   []CorrelationKey `json:"correlations"`
	AnomalySamples []AnomalySample  `json:"anomaly_samples,omitempty"`
}

// ExportFiles lists the JSON artefacts written for one export version.
type ExportFiles struct {
	Directory string `json:"directory"`
	Bundle    string `json:"bundle"`
	Manifest  string `json:"manifest"`
	Receipt   string `json:"receipt"`
	Page      string `json:"page,omitempty"`
}

// ExportReceipt is the permissioned receipt returned by the export API
// and rendered by the audit receipt page. It is also the ledger record
// for the incremental range.
type ExportReceipt struct {
	ExportID     string           `json:"export_id"`
	Version      int              `json:"version"`
	Mode         string           `json:"mode"`
	CreatedAt    time.Time        `json:"created_at"`
	RequestedBy  ActorRef         `json:"requested_by"`
	Range        IncrementalRange `json:"range"`
	ChainCount   int              `json:"chain_count"`
	EventCount   int              `json:"event_count"`
	Masking      MaskingReport    `json:"masking"`
	Files        ExportFiles      `json:"files"`
	PageURL      string           `json:"page_url"`
	BundleSHA256 string           `json:"bundle_sha256"`
	Note         string           `json:"note,omitempty"`
}

// Manifest is the JSON sidecar that retains the export incremental
// range and the masking field inventory for offline verification.
type Manifest struct {
	ManifestVersion  string            `json:"manifest_version"`
	ExportID         string            `json:"export_id"`
	Version          int               `json:"version"`
	GeneratedAt      time.Time         `json:"generated_at"`
	IncrementalRange IncrementalRange  `json:"incremental_range"`
	Masking          MaskingReport     `json:"masking"`
	BundleSHA256     string            `json:"bundle_sha256"`
	Files            map[string]string `json:"files"`
	Note             string            `json:"note,omitempty"`
}

// BundleStats holds aggregate counters for an export bundle.
type BundleStats struct {
	EventCount        int          `json:"event_count"`
	ChainCount        int          `json:"chain_count"`
	EventsByKind      map[Kind]int `json:"events_by_kind"`
	AnomalousChains   int          `json:"anomalous_chains"`
	MaskedOccurrences int          `json:"masked_occurrences"`
	CorrelationKeys   int          `json:"correlation_keys"`
}

// ExportBundle is the masked, chain-aggregated export payload.
type ExportBundle struct {
	ExportID         string           `json:"export_id"`
	Version          int              `json:"version"`
	Mode             string           `json:"mode"`
	GeneratedAt      time.Time        `json:"generated_at"`
	IncrementalRange IncrementalRange `json:"incremental_range"`
	Chains           []ChainSummary   `json:"chains"`
	AnomalySamples   []AnomalySample  `json:"anomaly_samples"`
	Masking          MaskingReport    `json:"masking"`
	Stats            BundleStats      `json:"stats"`
	Note             string           `json:"note,omitempty"`
}

// DeletionTarget selects the events a deletion request applies to.
type DeletionTarget struct {
	Type string `json:"type"` // event | chain | subject
	ID   string `json:"id"`
}

// DeletionRequest is a field-scoped erasure request. Only fields listed
// in the deletion allowlist may be removed.
type DeletionRequest struct {
	RequestID string         `json:"request_id"`
	Target    DeletionTarget `json:"target"`
	Fields    []string       `json:"fields"`
	Reason    string         `json:"reason"`
}

// RemovedField records one field path and how many event occurrences
// were scrubbed.
type RemovedField struct {
	Path        string `json:"path"`
	Occurrences int    `json:"occurrences"`
}

// DeletionRecord is the persistent ledger entry for a deletion request,
// including rejected requests so attempts are auditable.
type DeletionRecord struct {
	DeletionID      string         `json:"deletion_id"`
	RequestID       string         `json:"request_id"`
	CreatedAt       time.Time      `json:"created_at"`
	Actor           ActorRef       `json:"actor"`
	Target          DeletionTarget `json:"target"`
	RequestedFields []string       `json:"requested_fields"`
	AllowedFields   []string       `json:"allowed_fields"`
	RemovedFields   []RemovedField `json:"removed_fields,omitempty"`
	RejectedFields  []string       `json:"rejected_fields,omitempty"`
	EventsAffected  int            `json:"events_affected"`
	Status          string         `json:"status"` // applied | rejected
	Reason          string         `json:"reason,omitempty"`
	Message         string         `json:"message,omitempty"`
}
