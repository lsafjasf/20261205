// Package model defines the tenant AI configuration domain shared by the
// drift detector, standard-library validator, local mock and remediator.
package model

// Dimension names of the four configuration surfaces under drift control.
const (
	DimensionRoute  = "route"
	DimensionPrompt = "prompt"
	DimensionModel  = "model"
	DimensionTool   = "tool"
)

// Config is the tenant's live AI configuration: routing, prompts, models and
// tool permissions. Every field is validated with the Go 1.24 standard
// library by internal/validate before a baseline is approved or a fix runs.
type Config struct {
	TenantID        string           `json:"tenantId"`
	TenantName      string           `json:"tenantName,omitempty"`
	Routes          []Route          `json:"routes"`
	Prompts         []Prompt         `json:"prompts"`
	Models          []Model          `json:"models"`
	ToolPermissions []ToolPermission `json:"toolPermissions"`
}

// Route is one tenant routing rule for an AI gateway endpoint.
type Route struct {
	ID           string `json:"id"`
	Name         string `json:"name,omitempty"`
	Method       string `json:"method"`
	Path         string `json:"path"`
	Upstream     string `json:"upstream"`
	ModelID      string `json:"modelId"`
	TimeoutMS    int    `json:"timeoutMs"`
	RateLimitRPM int    `json:"rateLimitRpm"`
	Enabled      bool   `json:"enabled"`
}

// Prompt is a versioned tenant prompt template. Templates use Go
// text/template syntax and are parsed by the validator.
type Prompt struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Template string `json:"template"`
	ModelID  string `json:"modelId,omitempty"`
	Active   bool   `json:"active"`
}

// Model is a model endpoint configuration visible to the tenant.
type Model struct {
	ID            string  `json:"id"`
	Provider      string  `json:"provider"`
	DisplayName   string  `json:"displayName"`
	ContextWindow int     `json:"contextWindow"`
	MaxTokens     int     `json:"maxTokens"`
	Temperature   float64 `json:"temperature"`
	CostPer1K     float64 `json:"costPer1kInput"`
	Enabled       bool    `json:"enabled"`
}

// ToolPermission is the tenant grant for one callable tool.
type ToolPermission struct {
	ToolName        string   `json:"toolName"`
	DisplayName     string   `json:"displayName,omitempty"`
	Allowed         bool     `json:"allowed"`
	Scopes          []string `json:"scopes"`
	RiskLevel       string   `json:"riskLevel"`
	RequireApproval bool     `json:"requireApproval"`
}

// EditEvent is a recorded manual edit observed on the tenant configuration.
type EditEvent struct {
	ID        string `json:"id"`
	At        string `json:"at"`
	Actor     string `json:"actor"`
	Source    string `json:"source"`
	Dimension string `json:"dimension"`
	EntityID  string `json:"entityId"`
	Field     string `json:"field,omitempty"`
	Note      string `json:"note,omitempty"`
}

// ActualState is the on-disk envelope of the tenant's current live config.
type ActualState struct {
	TenantID  string      `json:"tenantId"`
	UpdatedAt string      `json:"updatedAt"`
	Config    Config      `json:"config"`
	EditLog   []EditEvent `json:"editLog,omitempty"`
}

// Baseline is an approved, immutable configuration snapshot.
type Baseline struct {
	TenantID   string `json:"tenantId"`
	Version    int    `json:"version"`
	ApprovedAt string `json:"approvedAt"`
	ApprovedBy string `json:"approvedBy"`
	Reason     string `json:"reason,omitempty"`
	Config     Config `json:"config"`
	// SHA256 is the hex digest of the canonical JSON encoding of Config.
	SHA256 string `json:"sha256"`
	// PrevSHA256 links this baseline to the previous approved version.
	PrevSHA256 string `json:"prevSha256,omitempty"`
}

// DimensionCN returns the Chinese display name for a dimension.
func DimensionCN(dimension string) string {
	switch dimension {
	case DimensionRoute:
		return "路由"
	case DimensionPrompt:
		return "提示词"
	case DimensionModel:
		return "模型"
	case DimensionTool:
		return "工具权限"
	default:
		return dimension
	}
}
