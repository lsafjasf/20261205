package domain

// ScopeKind 表示安全策略所在的层级。
// 层级由宽到窄依次为：平台 -> 租户 -> 功能 -> 运行中任务。
type ScopeKind string

const (
	ScopePlatform ScopeKind = "platform"
	ScopeTenant   ScopeKind = "tenant"
	ScopeFunction ScopeKind = "function"
	ScopeTask     ScopeKind = "task"
)

// Level 返回层级的数值，数值越大作用范围越窄。
func (k ScopeKind) Level() int {
	switch k {
	case ScopePlatform:
		return 0
	case ScopeTenant:
		return 1
	case ScopeFunction:
		return 2
	case ScopeTask:
		return 3
	default:
		return -1
	}
}

// Scope 定位一条策略规则所挂载的节点。
type Scope struct {
	Kind ScopeKind `json:"kind"`
	ID   string    `json:"id"`
	// ParentID 指向上一层级节点，平台层该字段为空。
	ParentID string `json:"parentId,omitempty"`
}

// Rule 是一条 AI 安全策略规则。
type Rule struct {
	ID       string `json:"id"`
	Scope    Scope  `json:"scope"`
	Resource string `json:"resource"`
	Action   string `json:"action"`
	// Effect 仅允许 allow / deny。
	Effect string `json:"effect"`
	// Enabled=false 表示规则被停用，停用规则在评估时视为不存在。
	Enabled bool `json:"enabled"`
	// Description 为可选的人类可读说明。
	Description string `json:"description,omitempty"`
}

// RuleKey 标识规则在某一作用域内保护的对象。
type RuleKey struct {
	Resource string `json:"resource"`
	Action   string `json:"action"`
}

// Key 返回规则保护对象键。
func (r Rule) Key() RuleKey {
	return RuleKey{Resource: r.Resource, Action: r.Action}
}

// Task 表示一个运行中的任务，其策略在启动时被固定。
type Task struct {
	ID         string `json:"id"`
	FunctionID string `json:"functionId"`
	Running    bool   `json:"running"`
	// StartedAt 为任务启动时间（RFC3339）。
	StartedAt string `json:"startedAt"`
	// StartupPolicyID 指向启动时生效的策略快照标识。
	StartupPolicyID string `json:"startupPolicyId"`
}

// Snapshot 是某一时刻的完整策略与任务样本。
type Snapshot struct {
	PolicyID string `json:"policyId"`
	Rules    []Rule `json:"rules"`
	Tasks    []Task `json:"tasks"`
}

// 规则效果常量。
const (
	EffectAllow = "allow"
	EffectDeny  = "deny"
)
