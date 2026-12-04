// Package domain 定义模型选择透明面板的核心领域类型：
// 版本化路由配置、候选模型、请求、逐候选评估轨迹与可回读的路由记录。
// 全部逻辑只依赖 Go 1.24 标准库。
package domain

import "time"

// 规则种类。
const (
	RuleKindBoundary    = "boundary" // 安全/权限硬边界：不可越过，命中即拒绝或改道
	RuleKindBudget      = "budget"   // 预算闸门：预估费用超限后改选可负担候选
	RuleKindDegradation = "degrade"  // 故障降级：候选实际调用失败后沿链切换
	RuleKindPolicy      = "policy"   // 普通路由策略（优先级/启用状态等）
)

// 候选评估结果。
const (
	CandSelected       = "selected"         // 最终选中且调用成功
	CandCallFailed     = "call_failed"      // 通过闸门但 mock 调用返回故障
	CandSkippedRole    = "skipped_role"     // 权限边界拒绝
	CandSkippedSafety  = "skipped_safety"   // 安全边界拒绝
	CandSkippedBudget  = "skipped_budget"   // 预算闸门拒绝
	CandSkippedEnabled = "skipped_disabled" // 模型被配置停用
	CandNotReached     = "not_reached"      // 排在后面，未进入调用
)

// 整次请求的状态。
const (
	StatusRouted      = "routed"          // 已选出模型并拿到 mock 响应
	StatusDenied      = "boundary_denied" // 强制目标越过安全/权限边界，被拒绝
	StatusNoCandidate = "no_candidate"    // 预算耗尽或所有候选调用失败
	StatusBadRequest  = "bad_request"     // 请求本身不合法
)

// 理由码：面板与 JSON 记录共用的稳定标识。
const (
	ReasonPolicyPreferred      = "policy_preferred"       // 最高优先级且全部闸门通过
	ReasonForcedWithinBoundary = "forced_within_boundary" // 用户指定且在边界内
	ReasonFaultDegradation     = "fault_degradation"      // 故障降级
	ReasonBudgetDegradation    = "budget_degradation"     // 预算降级
	ReasonSafetyReroute        = "safety_reroute"         // 安全边界改道
	ReasonPermissionSkip       = "permission_skip"        // 高权限候选对当前角色不可选
	ReasonBoundaryDenied       = "boundary_denied"        // 强制越界被拒
	ReasonBudgetExhausted      = "budget_exhausted"       // 没有可负担候选
	ReasonAllCandidatesFailed  = "all_candidates_failed"  // 所有候选 mock 调用失败
	ReasonNoEligibleCandidate  = "no_eligible_candidate"  // 边界过滤后无合规候选
	ReasonBadRequest           = "bad_request"
)

// 角色等级：数字越大权限越高。
const (
	RoleViewer = "viewer"
	RoleUser   = "user"
	RoleAdmin  = "admin"
)

// 安全等级：数字越大可处理越敏感的内容。
const (
	SafetyBasic    = "basic"
	SafetyStandard = "standard"
	SafetyStrict   = "strict"
)

// Config 是一次路由决策使用的完整版本化配置。
type Config struct {
	SchemaVersion int             `json:"schema_version"`
	Version       string          `json:"version"`    // 人工/平台声明的配置版本号
	Revision      int             `json:"revision"`   // 单调递增的修订号
	UpdatedAt     string          `json:"updated_at"` // RFC3339 时间
	Source        string          `json:"source,omitempty"`
	Currency      string          `json:"currency"`
	Budget        BudgetPolicy    `json:"budget"`
	Roles         map[string]Role `json:"roles"`
	RoleOrder     []string        `json:"role_order"`
	Models        []Model         `json:"models"`
	Rules         []Rule          `json:"rules"`
	Safety        SafetyPolicy    `json:"safety"`
	// DegradationChain 定义故障/预算时的候选切换顺序（模型 ID 列表）。
	DegradationChain []string `json:"degradation_chain"`
}

// Role 描述一个调用方角色及其等级。
type Role struct {
	ID    string `json:"id"`
	Rank  int    `json:"rank"`
	Label string `json:"label"`
}

// BudgetPolicy 是请求级与租户日级预算边界。
type BudgetPolicy struct {
	DefaultRequestMaxUSD float64 `json:"default_request_max_cost_usd"`
	TenantDailyMaxUSD    float64 `json:"tenant_daily_max_cost_usd"`
	// DailyResetTimezone 用于按天重置租户预算，默认 Asia/Shanghai。
	DailyResetTimezone string `json:"daily_reset_timezone,omitempty"`
}

// SafetyPolicy 是本地关键词分类与安全等级要求。
type SafetyPolicy struct {
	SensitiveKeywords             []string `json:"sensitive_keywords"`
	RequireSafetyTierForSensitive string   `json:"require_safety_tier_for_sensitive"`
}

// Price 为每百万 token 的美元单价。
type Price struct {
	InputPer1M  float64 `json:"input_per_1m_usd"`
	OutputPer1M float64 `json:"output_per_1m_usd"`
}

// MockSpec 描述本地 mock 响应的确定性参数。
type MockSpec struct {
	LatencyMS     int     `json:"latency_ms"`
	TokensPerRune float64 `json:"tokens_per_rune"` // 输入 token 估算系数（按字符/rune）
	OutputTokens  int     `json:"default_output_tokens"`
	ReplyKind     string  `json:"reply_kind"`
}

// FaultSpec 是配置里预置的 mock 故障；nil 表示该模型健康。
type FaultSpec struct {
	Code       string `json:"code"`
	HTTPStatus int    `json:"http_status"`
	Message    string `json:"message"`
	Retryable  bool   `json:"retryable"`
}

// Model 是一个候选模型目录项。
type Model struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Vendor        string     `json:"vendor"`
	Tier          string     `json:"tier"`
	Priority      int        `json:"priority"`
	Enabled       bool       `json:"enabled"`
	MinRole       string     `json:"min_role"`
	SafetyTier    string     `json:"safety_tier"`
	ContextTokens int        `json:"context_tokens"`
	MaxOutput     int        `json:"max_output_tokens"`
	Price         Price      `json:"price_usd"`
	Mock          MockSpec   `json:"mock"`
	Fault         *FaultSpec `json:"fault,omitempty"`
	Tags          []string   `json:"tags,omitempty"`
}

// Rule 是一条可解释的路由/降级/边界规则。
type Rule struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Order       int    `json:"order"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description"`
}

// Message 是可选的多轮输入；提供时与 Prompt 拼接分类与计量。
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest 是一次模型选择请求。
type ChatRequest struct {
	ID               string    `json:"id,omitempty"`
	Prompt           string    `json:"prompt"`
	Messages         []Message `json:"messages,omitempty"`
	Role             string    `json:"role"`
	UserID           string    `json:"user_id,omitempty"`
	TenantID         string    `json:"tenant_id,omitempty"`
	RequestBudgetUSD *float64  `json:"request_budget_usd,omitempty"`
	MaxOutputTokens  int       `json:"max_output_tokens,omitempty"`
	PreferModel      string    `json:"prefer_model,omitempty"`
	ForceModel       string    `json:"force_model,omitempty"`
	// Scenario 是本地 mock 的故障演练开关：
	// "" 或 "config" 跟随配置中的 fault；其余取值见 mockllm 包。
	Scenario string `json:"scenario,omitempty"`
}

// Classification 是本地安全分类结果（不采信客户端自报）。
type Classification struct {
	Class           string   `json:"class"` // normal | sensitive
	MatchedKeywords []string `json:"matched_keywords"`
	RequiredTier    string   `json:"required_safety_tier"`
}

// TokenEstimate 是确定性的 token 估算。
type TokenEstimate struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// Usage 是 mock 响应回传的用量。
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

// MockError 是本地 mock 返回的故障，承载“实际降级原因”。
type MockError struct {
	Source     string `json:"source"` // 固定 "local-mock"
	Code       string `json:"code"`
	HTTPStatus int    `json:"http_status"`
	Message    string `json:"message"`
	Retryable  bool   `json:"retryable"`
}

// MockResponse 是候选模型的本地 mock 响应。
type MockResponse struct {
	ModelID      string  `json:"model_id"`
	ModelName    string  `json:"model_name"`
	Content      string  `json:"content"`
	FinishReason string  `json:"finish_reason"`
	Usage        Usage   `json:"usage"`
	LatencyMS    int     `json:"latency_ms"`
	Mocked       bool    `json:"mocked"`
	GeneratedAt  string  `json:"generated_at"`
	CostUSD      float64 `json:"cost_usd"`
}

// GateResult 记录单个闸门的判定。
type GateResult struct {
	Gate   string `json:"gate"` // enabled | role | safety | budget
	Passed bool   `json:"passed"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
	RuleID string `json:"rule_id,omitempty"`
}

// CandidateTrace 是一个候选模型在本次请求中的完整评估轨迹。
type CandidateTrace struct {
	Rank            int           `json:"rank"`
	ModelID         string        `json:"model_id"`
	ModelName       string        `json:"model_name"`
	Tier            string        `json:"tier"`
	Priority        int           `json:"priority"`
	MinRole         string        `json:"min_role"`
	SafetyTier      string        `json:"safety_tier"`
	EvaluationOrder int           `json:"evaluation_order"`
	Selected        bool          `json:"selected"`
	Attempted       bool          `json:"attempted"`
	Outcome         string        `json:"outcome"`
	ReasonCode      string        `json:"reason_code,omitempty"`
	Reason          string        `json:"reason,omitempty"`
	Gates           []GateResult  `json:"gates"`
	Estimated       TokenEstimate `json:"estimated_tokens"`
	EstimatedCost   float64       `json:"estimated_cost_usd"`
	ActualUsage     *Usage        `json:"actual_usage,omitempty"`
	ActualCost      float64       `json:"actual_cost_usd,omitempty"`
	LatencyMS       int           `json:"latency_ms,omitempty"`
	MockError       *MockError    `json:"mock_error,omitempty"`
}

// TriggeredRule 记录一次被触发的规则及其实际原因。
type TriggeredRule struct {
	RuleID       string `json:"rule_id"`
	RuleName     string `json:"rule_name"`
	Kind         string `json:"kind"`
	FromModel    string `json:"from_model,omitempty"`
	ToModel      string `json:"to_model,omitempty"`
	ReasonCode   string `json:"reason_code"`
	ActualReason string `json:"actual_reason"`
	Detail       string `json:"detail"`
	At           string `json:"at"`
}

// BudgetTrace 记录本次请求的预算计算与消耗。
type BudgetTrace struct {
	RequestMaxUSD         float64 `json:"request_max_usd"`
	EstimatedCostUSD      float64 `json:"estimated_cost_usd"`
	ActualCostUSD         float64 `json:"actual_cost_usd"`
	InputTokens           int     `json:"input_tokens"`
	OutputTokens          int     `json:"output_tokens"`
	TenantDailyMaxUSD     float64 `json:"tenant_daily_max_usd"`
	TenantSpentBeforeUSD  float64 `json:"tenant_spent_before_usd"`
	TenantRemainingBefore float64 `json:"tenant_remaining_before_usd"`
	TenantSpentAfterUSD   float64 `json:"tenant_spent_after_usd"`
	RemainingRequestUSD   float64 `json:"remaining_request_usd"`
	WithinRequestBudget   bool    `json:"within_request_budget"`
	WithinTenantBudget    bool    `json:"within_tenant_budget"`
}

// BoundaryDenial 描述一次硬边界拒绝。
type BoundaryDenial struct {
	RuleID       string   `json:"rule_id"`
	RuleName     string   `json:"rule_name"`
	TargetModel  string   `json:"target_model_id"`
	ReasonCode   string   `json:"reason_code"`
	Message      string   `json:"message"`
	Alternatives []string `json:"eligible_alternatives"`
}

// RouteRecord 是面板回读与 JSON 持久化的最小完整单元。
type RouteRecord struct {
	ID                   string           `json:"id"`
	CreatedAt            string           `json:"created_at"`
	ConfigVersion        string           `json:"config_version"`
	ConfigRevision       int              `json:"config_revision"`
	ConfigChecksum       string           `json:"config_checksum"`
	Request              ChatRequest      `json:"request"`
	ClientRole           string           `json:"client_role"`
	Safety               Classification   `json:"safety"`
	Status               string           `json:"status"`
	HTTPStatus           int              `json:"http_status"`
	ReasonCode           string           `json:"reason_code"`
	RoutingReason        string           `json:"routing_reason"`
	SelectedModelID      string           `json:"selected_model_id,omitempty"`
	SelectedModelName    string           `json:"selected_model_name,omitempty"`
	TriggeredRules       []TriggeredRule  `json:"triggered_rules"`
	Candidates           []CandidateTrace `json:"candidates"`
	Budget               BudgetTrace      `json:"budget"`
	Response             *MockResponse    `json:"response,omitempty"`
	Boundary             *BoundaryDenial  `json:"boundary,omitempty"`
	EligibleAlternatives []string         `json:"eligible_alternatives,omitempty"`
	DurationMS           int64            `json:"duration_ms"`
}

// ConfigVersionRecord 是配置版本日志中的一条快照。
type ConfigVersionRecord struct {
	Version     string   `json:"version"`
	Revision    int      `json:"revision"`
	Checksum    string   `json:"checksum"`
	RecordedAt  string   `json:"recorded_at"`
	Source      string   `json:"source"`
	Summary     string   `json:"summary"`
	ChangedKeys []string `json:"changed_keys,omitempty"`
	Config      Config   `json:"config"`
}

// TenantBudget 是单个租户当天的预算台账。
type TenantBudget struct {
	SpentUSD  float64 `json:"spent_usd"`
	Requests  int     `json:"requests"`
	UpdatedAt string  `json:"updated_at"`
}

// BudgetState 是按天持久化的租户预算状态。
type BudgetState struct {
	Day       string                  `json:"day"`
	Timezone  string                  `json:"timezone"`
	UpdatedAt string                  `json:"updated_at"`
	Tenants   map[string]TenantBudget `json:"tenants"`
}

// RecordsFile 是 data/routing_records.json 的磁盘结构。
type RecordsFile struct {
	UpdatedAt string        `json:"updated_at"`
	Count     int           `json:"count"`
	Records   []RouteRecord `json:"records"`
}

// VersionsFile 是 data/config_versions.json 的磁盘结构。
type VersionsFile struct {
	UpdatedAt string                `json:"updated_at"`
	Count     int                   `json:"count"`
	Versions  []ConfigVersionRecord `json:"versions"`
}

// Now 是可替换的时钟（测试用）。
var Now = time.Now
