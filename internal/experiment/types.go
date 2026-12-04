package experiment

import "time"

// Status 表示实验生命周期状态。
type Status string

const (
	StatusRunning Status = "running"
	StatusStopped Status = "stopped"
)

// Group 是单个实验分组（桶），Rollout 为该组的归一化权重，
// 同一实验所有分组的 Rollout 之和必须为 100。
type Group struct {
	Name    string `json:"name"`
	Rollout int    `json:"rollout"`
}

// Experiment 是实验定义。
//
// 同一 ConflictDomain（冲突域）下的实验相互冲突：每个用户在同一个
// 冲突域内最多只能归属一个实验，由优先级解析器决定胜者。
// Priority 数值越大优先级越高；mock 解析器还支持显式覆盖规则。
type Experiment struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	ConflictDomain string     `json:"conflict_domain"`
	Status         Status     `json:"status"`
	Priority       int        `json:"priority"`
	Groups         []Group    `json:"groups"`
	StartedAt      time.Time  `json:"started_at"`
	StoppedAt      *time.Time `json:"stopped_at,omitempty"`
}

// Assignment 是一条用户分流归属记录，停止实验后该记录仍保留。
type Assignment struct {
	ExperimentID string `json:"experiment_id"`
	GroupName    string `json:"group_name"`
	// Bucket 为稳定哈希落到的 0-99 桶号，是可复核的分流依据。
	Bucket int `json:"bucket"`
	// Basis 记录分流时参与哈希的输入与算法，便于审计复算。
	Basis      HashBasis `json:"basis"`
	AssignedAt time.Time `json:"assigned_at"`
	// Reassigned 表示该归属是否因实验停止等原因被重新解析过；
	// 单纯的用户属性变化不会触发重分流，因此不会置位。
	Reassigned bool `json:"reassigned,omitempty"`
	// Retained 标记实验已停止但历史归属被保留。
	Retained bool `json:"retained,omitempty"`
	Active   bool `json:"active"`
}

// HashBasis 描述一次稳定哈希分流的完整依据。
type HashBasis struct {
	Algorithm string `json:"algorithm"`
	Salt      string `json:"salt"`
	HashInput string `json:"hash_input"`
	// IdentityKey 是参与哈希的稳定身份键（用户 ID），
	// 用户属性不参与哈希，因此属性变化不影响分组。
	IdentityKey string `json:"identity_key"`
	Buckets     int    `json:"buckets"`
}

// UserSnapshot 持久化用户最新属性快照。属性快照用于审计与展示，
// 不参与分流哈希；属性变化只更新快照，绝不改变既有归属。
type UserSnapshot struct {
	UserID    string         `json:"user_id"`
	Attrs     map[string]any `json:"attrs"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// ConflictNotice 描述一次分流中发生的冲突及优先级裁决结果。
type ConflictNotice struct {
	Domain   string   `json:"domain"`
	WinnerID string   `json:"winner_id"`
	LoserIDs []string `json:"loser_ids"`
	Rule     string   `json:"rule"`
	Reason   string   `json:"reason"`
}

// EvaluateResult 是一次分流评估的返回结果。
type EvaluateResult struct {
	UserID      string           `json:"user_id"`
	Assignments []Assignment     `json:"assignments"`
	Conflicts   []ConflictNotice `json:"conflicts"`
}
