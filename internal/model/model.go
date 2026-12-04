// Package model 定义安全事件时间线的核心数据结构。
package model

import "time"

// 五类事件：提示词、检索、工具、模型响应、人工处置。
const (
	TypePrompt    = "prompt"
	TypeRetrieval = "retrieval"
	TypeTool      = "tool"
	TypeResponse  = "response"
	TypeManual    = "manual"
)

// 事件状态。
const (
	StatusActive  = "active"
	StatusRevoked = "revoked"
)

// 事件来源。
const (
	SourceIngest   = "ingest"
	SourceBackfill = "backfill"
	SourceSeed     = "seed"
)

// 版本动作。
const (
	ActionCreate          = "create"
	ActionRevoke          = "revoke"
	ActionBackfill        = "backfill"
	ActionConfirmEvidence = "confirm_evidence"
)

// Event 是时间线上的一条事件记录。Payload 中的敏感字段在入库前已脱敏。
type Event struct {
	EventID       string         `json:"event_id"`
	CorrelationID string         `json:"correlation_id"`
	Type          string         `json:"type"`
	Timestamp     time.Time      `json:"timestamp"`
	Actor         string         `json:"actor"`
	Payload       map[string]any `json:"payload"`
	Version       int            `json:"version"`
	Status        string         `json:"status"`
	Source        string         `json:"source"`
	RefEventID    string         `json:"ref_event_id,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}

// VersionRecord 是 append-only 的版本留痕，撤销与补录都会新增记录而非覆盖。
type VersionRecord struct {
	VersionID     string    `json:"version_id"`
	EventID       string    `json:"event_id"`
	CorrelationID string    `json:"correlation_id"`
	Action        string    `json:"action"`
	Timestamp     time.Time `json:"timestamp"`
	Operator      string    `json:"operator"`
	Reason        string    `json:"reason,omitempty"`
	Snapshot      *Event    `json:"snapshot,omitempty"`
}

// Evidence 是已确认的攻击证据，一经确认即不可变。
type Evidence struct {
	EvidenceID    string    `json:"evidence_id"`
	EventID       string    `json:"event_id"`
	CorrelationID string    `json:"correlation_id"`
	ConfirmedAt   time.Time `json:"confirmed_at"`
	ConfirmedBy   string    `json:"confirmed_by"`
	Reason        string    `json:"reason"`
	EventSnapshot Event     `json:"event_snapshot"`
	Checksum      string    `json:"checksum"`

	// Verified 不持久化（JSON 忽略），加载/读取时根据 Checksum 重新校验得出；
	// 对外输出由 web 层的 EvidenceView 携带。
	Verified bool `json:"-"`
}

// Anomaly 是本地 mock 提供的异常关联。文件中的 Indicators 为原始值，
// 载入 mock 时经同一 Masker 脱敏，保证与事件库中的脱敏令牌仍可关联。
type Anomaly struct {
	AnomalyID        string   `json:"anomaly_id"`
	CorrelationID    string   `json:"correlation_id"`
	Rule             string   `json:"rule"`
	Severity         string   `json:"severity"`
	Summary          string   `json:"summary"`
	Indicators       []string `json:"indicators"`
	LinkedEventTypes []string `json:"linked_event_types"`
}

// ValidType 报告事件类型是否合法。
func ValidType(t string) bool {
	switch t {
	case TypePrompt, TypeRetrieval, TypeTool, TypeResponse, TypeManual:
		return true
	default:
		return false
	}
}
