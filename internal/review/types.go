package review

import "time"

// FailureType 失败任务类型：结构错误、工具失败、内容拦截、超时。
type FailureType string

const (
	FailureStructureError FailureType = "structure_error"
	FailureToolFailure    FailureType = "tool_failure"
	FailureContentBlocked FailureType = "content_blocked"
	FailureTimeout        FailureType = "timeout"
)

// Risk 风险等级。
type Risk string

const (
	RiskHigh   Risk = "high"
	RiskMedium Risk = "medium"
	RiskLow    Risk = "low"
)

// Recoverability 可恢复性。
type Recoverability string

const (
	RecoverAuto   Recoverability = "auto_recoverable"   // 可直接重试恢复
	RecoverConfig Recoverability = "config_recoverable" // 修复配置后恢复
	RecoverManual Recoverability = "manual_only"        // 仅人工处置
)

// ItemStatus 复核项状态。
type ItemStatus string

const (
	StatusOpen       ItemStatus = "open"
	StatusRetrying   ItemStatus = "retrying"
	StatusDowngraded ItemStatus = "downgraded"
	StatusClosed     ItemStatus = "closed"
	StatusRerunning  ItemStatus = "rerunning"
	StatusRecovered  ItemStatus = "recovered"
)

// Notification 失败任务上报通知。
type Notification struct {
	TaskID      string         `json:"task_id"`
	FailureType FailureType    `json:"failure_type"`
	OccurredAt  time.Time      `json:"occurred_at"`
	Detail      map[string]any `json:"detail"`
}

// ReviewItem 复核队列中的一项。
type ReviewItem struct {
	ID             string         `json:"id"`
	Fingerprint    string         `json:"fingerprint"`
	TaskID         string         `json:"task_id"`
	FailureType    FailureType    `json:"failure_type"`
	Risk           Risk           `json:"risk"`
	Recoverability Recoverability `json:"recoverability"`
	Status         ItemStatus     `json:"status"`
	Detail         map[string]any `json:"detail"`
	NotifyCount    int            `json:"notify_count"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

// ActionType 复核人处置动作：重试、降级、关闭。
type ActionType string

const (
	ActionRetry     ActionType = "retry"
	ActionDowngrade ActionType = "downgrade"
	ActionClose     ActionType = "close"
)

// ActionRecord 处置记录，必须包含原因。
type ActionRecord struct {
	ItemID    string     `json:"item_id"`
	Action    ActionType `json:"action"`
	Reason    string     `json:"reason"`
	Actor     string     `json:"actor"`
	CreatedAt time.Time  `json:"created_at"`
}

// Group 按风险与可恢复性分组的结果。
type Group struct {
	Risk           Risk           `json:"risk"`
	Recoverability Recoverability `json:"recoverability"`
	Items          []*ReviewItem  `json:"items"`
}

// QueueResult 复核队列页的数据结果。
type QueueResult struct {
	Groups []Group `json:"groups"`
	Total  int     `json:"total"`
}
