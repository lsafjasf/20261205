package main

import "time"

// Category 误报分析的三类结论，彼此独立、互不混同。
type Category string

const (
	// CategoryRealViolation 真实违规：内容确实违反规则，维持处置，不恢复。
	CategoryRealViolation Category = "real_violation"
	// CategoryContextMisunderstanding 上下文误解：审核模型缺少上下文导致误判。
	CategoryContextMisunderstanding Category = "context_misunderstanding"
	// CategoryRuleConflict 规则冲突：多条规则同时命中且结论矛盾。
	CategoryRuleConflict Category = "rule_conflict"
)

// CaseStatus 误报工单状态。
type CaseStatus string

const (
	StatusPending   CaseStatus = "pending"   // 待复核
	StatusReviewed  CaseStatus = "reviewed"  // 复核通过，规则/例外已更新
	StatusConfirmed CaseStatus = "confirmed" // 复核确认为真实违规
)

// ClassificationSample 内容分类样例（来自本地 mock）。
type ClassificationSample struct {
	ContentID  string   `json:"content_id"`
	Text       string   `json:"text"`
	Predicted  string   `json:"predicted"`  // 模型原始判定标签
	Confidence float64  `json:"confidence"` // 模型置信度
	HitRules   []string `json:"hit_rules"`  // 命中的规则 ID
	Labels     []string `json:"labels"`     // 人工标注的真实标签
}

// FalsePositiveCase 误报工单。
type FalsePositiveCase struct {
	ID        string               `json:"id"`
	Sample    ClassificationSample `json:"sample"`
	Category  Category             `json:"category"`
	Reason    string               `json:"reason"`
	Status    CaseStatus           `json:"status"`
	Contexts  []ContextSupplement  `json:"contexts"` // 用户/人工补充的上下文
	Reviews   []ReviewRecord       `json:"reviews"`  // 复核记录
	CreatedAt time.Time            `json:"created_at"`
	UpdatedAt time.Time            `json:"updated_at"`
}

// ContextSupplement 人工补充的上下文。补充上下文不会直接恢复内容。
type ContextSupplement struct {
	Author    string    `json:"author"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

// ReviewRecord 复核记录。
type ReviewRecord struct {
	Reviewer  string    `json:"reviewer"`
	Category  Category  `json:"category"` // 复核确认的分类
	Approved  bool      `json:"approved"` // 复核是否通过
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// Rule 审核规则。
type Rule struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
	Action  string `json:"action"` // block / review / allow
	Enabled bool   `json:"enabled"`
}

// Exception 规则例外，复核通过后为上下文误解类误报添加。
type Exception struct {
	RuleID    string    `json:"rule_id"`
	ContentID string    `json:"content_id"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}
