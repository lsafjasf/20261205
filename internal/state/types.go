// Package state 定义租户停用流程的持久化数据结构与 JSON 文件存储。
// 所有状态均以 JSON 文件落盘，保证分段任务与失败原因可跨进程恢复。
package state

import "time"

// 租户总体状态：停用未完成前始终保持 frozen。
const (
	TenantActive      = "active"      // 活跃，尚未开始停用
	TenantFrozen      = "frozen"      // 已冻结，停用进行中或因失败受阻
	TenantDeactivated = "deactivated" // 全部阶段成功，停用完成
)

// 阶段 / 分段任务 / 审计结果的状态枚举。
const (
	StagePending = "pending"
	StageRunning = "running"
	StageDone    = "done"
	StageFailed  = "failed"

	JobPending   = "pending"
	JobRunning   = "running"
	JobCompleted = "completed"
	JobFailed    = "failed"

	AuditSuccess = "success"
	AuditFailure = "failure"
	AuditResume  = "resume"
	AuditSkipped = "skipped"

	PurgeScheduled = "scheduled"
	PurgeCompleted = "completed"
)

// TenantRecord 是 <data-dir>/tenants/<tenant-id>.json 的根记录。
type TenantRecord struct {
	TenantID     string        `json:"tenant_id"`
	Name         string        `json:"name"`
	Status       string        `json:"status"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
	FrozenAt     *time.Time    `json:"frozen_at,omitempty"`
	Deactivation *Deactivation `json:"deactivation,omitempty"`
}

// Deactivation 记录一次停用流程的阶段进度与失败历史。
type Deactivation struct {
	StartedAt    time.Time              `json:"started_at"`
	CompletedAt  *time.Time             `json:"completed_at,omitempty"`
	CurrentStage string                 `json:"current_stage,omitempty"`
	MockBaseURL  string                 `json:"mock_base_url,omitempty"`
	Stages       map[string]*StageState `json:"stages"`
	Failures     []Failure              `json:"failures"`
	LastError    *Failure               `json:"last_error,omitempty"`
}

// StageState 描述单个编排阶段的执行状态（幂等、可重试）。
type StageState struct {
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	Attempts  int       `json:"attempts"`
	Count     int       `json:"count,omitempty"`
	Summary   string    `json:"summary,omitempty"`
	Error     string    `json:"error,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Failure 是最小必要的失败记录：只含阶段、分段、尝试次数与错误摘要。
type Failure struct {
	Stage   string    `json:"stage"`
	Segment int       `json:"segment,omitempty"`
	Attempt int       `json:"attempt,omitempty"`
	Error   string    `json:"error"`
	At      time.Time `json:"at"`
}

// SegmentJob 是导出 / 删除分段任务的检查点，落盘于 jobs/<tenant>-<kind>.json。
type SegmentJob struct {
	TenantID     string         `json:"tenant_id"`
	Kind         string         `json:"kind"` // export | delete
	Status       string         `json:"status"`
	SegmentSize  int            `json:"segment_size"`
	TotalSegs    int            `json:"total_segments"`
	TotalRecords int            `json:"total_records"`
	Segments     []SegmentState `json:"segments"`
	Failures     []Failure      `json:"failures"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

// SegmentState 是一个分段的检查点；RecordIDs 保证恢复时分段边界稳定。
type SegmentState struct {
	Index     int       `json:"index"`
	Status    string    `json:"status"`
	RecordIDs []string  `json:"record_ids"`
	Records   int       `json:"records"`
	Attempts  int       `json:"attempts"`
	Checksum  string    `json:"checksum,omitempty"`
	Artifact  string    `json:"artifact,omitempty"`
	Error     string    `json:"error,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AuditEntry 是审计 JSONL 的一行，刻意只保留最小必要字段，
// 不记录密钥、令牌或业务数据内容。
type AuditEntry struct {
	TS       time.Time `json:"ts"`
	TenantID string    `json:"tenant_id"`
	Action   string    `json:"action"`
	Stage    string    `json:"stage,omitempty"`
	Result   string    `json:"result"`
	Detail   string    `json:"detail,omitempty"`
}

// PurgeSchedule 是数据清除计划，落盘于 purge/<tenant>.json。
type PurgeSchedule struct {
	PurgeID        string     `json:"purge_id"`
	TenantID       string     `json:"tenant_id"`
	Status         string     `json:"status"`
	ScheduledAt    time.Time  `json:"scheduled_at"`
	CreatedAt      time.Time  `json:"created_at"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	ExportBundles  []string   `json:"export_bundles"`
	ExportSegments int        `json:"export_segments"`
	Note           string     `json:"note"`
}

// FaultPlan 是故障注入计划，用于验证失败阻断与分段恢复；
// Target 为阶段名或 "export"/"delete"，Segment 为 -1 表示阶段级故障。
type FaultPlan struct {
	Entries []FaultEntry `json:"faults"`
}

// FaultEntry 表示某目标在前 FailTimes 次尝试时返回模拟失败。
type FaultEntry struct {
	Target    string `json:"target"`
	Segment   int    `json:"segment"`
	FailTimes int    `json:"fail_times"`
}

// StageFault 返回阶段级故障规则是否在当前尝试次数下触发。
// attempt 为即将进行的尝试序号（从 1 开始）。
func (p FaultPlan) StageFault(stage string, attempt int) (FaultEntry, bool) {
	for _, e := range p.Entries {
		if e.Target == stage && e.Segment < 0 && attempt <= e.FailTimes {
			return e, true
		}
	}
	return FaultEntry{}, false
}

// SegmentFault 返回分段级故障规则是否在当前尝试次数下触发。
func (p FaultPlan) SegmentFault(kind string, segment, attempt int) (FaultEntry, bool) {
	for _, e := range p.Entries {
		if e.Target == kind && e.Segment == segment && attempt <= e.FailTimes {
			return e, true
		}
	}
	return FaultEntry{}, false
}
