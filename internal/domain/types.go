package domain

import "time"

const (
	KindModelCall = "model_call"
	KindToolCall  = "tool_call"

	ScopeFeature  = "feature"
	ScopeTeam     = "team"
	ScopeCustomer = "customer"
)

type Approval struct {
	Status     string     `json:"status"`
	Approver   string     `json:"approver,omitempty"`
	ApprovedAt *time.Time `json:"approved_at,omitempty"`
	Comment    string     `json:"comment,omitempty"`
}

func (a Approval) IsApproved() bool {
	return a.Status == "approved" && a.Approver != "" && a.ApprovedAt != nil
}

type Usage struct {
	InputTokens      int64 `json:"input_tokens"`
	OutputTokens     int64 `json:"output_tokens"`
	CacheReadTokens  int64 `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int64 `json:"cache_write_tokens,omitempty"`
}

type Event struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Timestamp time.Time `json:"timestamp"`
	Feature   string    `json:"feature"`
	Team      string    `json:"team"`
	Customer  string    `json:"customer"`
	Model     string    `json:"model,omitempty"`
	RetryOf   string    `json:"retry_of,omitempty"`
	Usage     *Usage    `json:"usage,omitempty"`
	Tool      string    `json:"tool,omitempty"`
	ToolCalls *int64    `json:"tool_calls,omitempty"`
	Note      string    `json:"note,omitempty"`
}

func (e Event) Retried() bool {
	return e.RetryOf != ""
}

type ModelPrice struct {
	Currency        string  `json:"currency"`
	InputPer1K      float64 `json:"input_per_1k"`
	OutputPer1K     float64 `json:"output_per_1k"`
	CacheReadPer1K  float64 `json:"cache_read_per_1k"`
	CacheWritePer1K float64 `json:"cache_write_per_1k"`
}

type ToolPrice struct {
	Currency string  `json:"currency"`
	PerCall  float64 `json:"per_call"`
}

type PriceVersion struct {
	ID            string                `json:"id"`
	EffectiveFrom time.Time             `json:"effective_from"`
	EffectiveTo   *time.Time            `json:"effective_to,omitempty"`
	Models        map[string]ModelPrice `json:"models"`
	Tools         map[string]ToolPrice  `json:"tools,omitempty"`
	Note          string                `json:"note,omitempty"`
}

type PriceCatalog struct {
	SchemaVersion int            `json:"schema_version"`
	Versions      []PriceVersion `json:"versions"`
}

type Budget struct {
	ID            string     `json:"id"`
	Scope         string     `json:"scope"`
	Key           string     `json:"key"`
	EffectiveFrom time.Time  `json:"effective_from"`
	EffectiveTo   *time.Time `json:"effective_to,omitempty"`
	Amount        float64    `json:"amount"`
	Currency      string     `json:"currency"`
	Approval      Approval   `json:"approval"`
	Note          string     `json:"note,omitempty"`
}

type BudgetArchive struct {
	SchemaVersion int      `json:"schema_version"`
	Budgets       []Budget `json:"budgets"`
}

type RuleMatch struct {
	EventID  string `json:"event_id,omitempty"`
	Feature  string `json:"feature,omitempty"`
	Team     string `json:"team,omitempty"`
	Customer string `json:"customer,omitempty"`
	Model    string `json:"model,omitempty"`
	Tool     string `json:"tool,omitempty"`
}

type Attribution struct {
	Feature  string `json:"feature,omitempty"`
	Team     string `json:"team,omitempty"`
	Customer string `json:"customer,omitempty"`
}

type Rule struct {
	ID            string      `json:"id"`
	Revision      int         `json:"revision"`
	Match         RuleMatch   `json:"match"`
	Assign        Attribution `json:"assign"`
	EffectiveFrom time.Time   `json:"effective_from"`
	EffectiveTo   *time.Time  `json:"effective_to,omitempty"`
	Approval      Approval    `json:"approval"`
	Reason        string      `json:"reason"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
	ArchivedAt    *time.Time  `json:"archived_at,omitempty"`
}

type RuleArchive struct {
	SchemaVersion int    `json:"schema_version"`
	Rules         []Rule `json:"rules"`
}

type Adjustment struct {
	ID            string     `json:"id"`
	SourcePeriod  string     `json:"source_period"`
	TargetPeriod  string     `json:"target_period"`
	Scope         string     `json:"scope"`
	Key           string     `json:"key"`
	Amount        float64    `json:"amount"`
	Currency      string     `json:"currency"`
	Reason        string     `json:"reason"`
	Explanation   string     `json:"explanation"`
	EffectiveFrom time.Time  `json:"effective_from"`
	Approval      Approval   `json:"approval"`
	CreatedAt     time.Time  `json:"created_at"`
	ArchivedAt    *time.Time `json:"archived_at,omitempty"`
}

type AdjustmentArchive struct {
	SchemaVersion int          `json:"schema_version"`
	Adjustments   []Adjustment `json:"adjustments"`
}

type EventsArchive struct {
	SchemaVersion int       `json:"schema_version"`
	Source        string    `json:"source"`
	FetchedAt     time.Time `json:"fetched_at"`
	Events        []Event   `json:"events"`
}
