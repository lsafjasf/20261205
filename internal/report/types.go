package report

import (
	"time"

	"costattribution/internal/domain"
	"costattribution/internal/period"
)

const SchemaVersion = 1

type Bucket struct {
	Currency         string        `json:"currency,omitempty"`
	CallCost         float64       `json:"call_cost"`
	RetryCost        float64       `json:"retry_cost"`
	CacheCost        float64       `json:"cache_cost"`
	ToolCost         float64       `json:"tool_cost"`
	AdjustmentCost   float64       `json:"adjustment_cost"`
	TotalCost        float64       `json:"total_cost"`
	KnownEvents      int           `json:"known_events"`
	MissingEvents    int           `json:"missing_events"`
	Complete         bool          `json:"complete"`
	RetryAttempts    int           `json:"retry_attempts"`
	ToolCalls        int64         `json:"tool_calls"`
	CacheReadTokens  int64         `json:"cache_read_tokens"`
	CacheWriteTokens int64         `json:"cache_write_tokens"`
	MissingReasons   []string      `json:"missing_reasons,omitempty"`
	ManualRuleIDs    []string      `json:"manual_rule_ids,omitempty"`
	Budget           *BudgetStatus `json:"budget"`
}

type BudgetStatus struct {
	Known         bool     `json:"known"`
	ID            string   `json:"id,omitempty"`
	Amount        *float64 `json:"amount"`
	Currency      string   `json:"currency,omitempty"`
	Spent         float64  `json:"spent"`
	Variance      *float64 `json:"variance"`
	SpendComplete bool     `json:"spend_complete"`
}

type MissingCost struct {
	EventID    string    `json:"event_id"`
	Timestamp  time.Time `json:"timestamp"`
	Period     string    `json:"period"`
	Feature    string    `json:"feature"`
	Team       string    `json:"team"`
	Customer   string    `json:"customer"`
	Model      string    `json:"model,omitempty"`
	Tool       string    `json:"tool,omitempty"`
	Components []string  `json:"components"`
	Reason     string    `json:"reason"`
}

type RuleApplication struct {
	RuleID        string     `json:"rule_id"`
	Revision      int        `json:"revision"`
	Approver      string     `json:"approver"`
	ApprovedAt    *time.Time `json:"approved_at,omitempty"`
	EffectiveFrom time.Time  `json:"effective_from"`
	EffectiveTo   *time.Time `json:"effective_to,omitempty"`
	Events        int        `json:"events"`
}

type AdjustmentLine struct {
	ID            string     `json:"id"`
	Delta         float64    `json:"delta"`
	CounterPeriod string     `json:"counter_period"`
	Explanation   string     `json:"explanation"`
	Approver      string     `json:"approver,omitempty"`
	ApprovedAt    *time.Time `json:"approved_at,omitempty"`
}

type AdjustmentView struct {
	ID            string          `json:"id"`
	SourcePeriod  string          `json:"source_period"`
	TargetPeriod  string          `json:"target_period"`
	Scope         string          `json:"scope"`
	Key           string          `json:"key"`
	Amount        float64         `json:"amount"`
	Currency      string          `json:"currency"`
	Reason        string          `json:"reason"`
	Explanation   string          `json:"explanation"`
	EffectiveFrom time.Time       `json:"effective_from"`
	Approval      domain.Approval `json:"approval"`
}

type PeriodReport struct {
	Period      string                        `json:"period"`
	From        time.Time                     `json:"from"`
	To          time.Time                     `json:"to"`
	Totals      Bucket                        `json:"totals"`
	Dimensions  map[string]map[string]*Bucket `json:"dimensions"`
	Missing     []MissingCost                 `json:"missing_costs"`
	Rules       []RuleApplication             `json:"rule_applications"`
	Adjustments []AdjustmentLine              `json:"adjustments"`
	Warnings    []string                      `json:"warnings,omitempty"`
	EventCount  int                           `json:"event_count"`
}

type RecomputeInfo struct {
	AffectedIntervals []period.Interval `json:"affected_intervals,omitempty"`
	AffectedPeriods   []string          `json:"affected_periods,omitempty"`
	RecomputedPeriods []string          `json:"recomputed_periods,omitempty"`
	ReusedPeriods     []string          `json:"reused_periods,omitempty"`
}

type Analysis struct {
	SchemaVersion int              `json:"schema_version"`
	GeneratedAt   time.Time        `json:"generated_at"`
	AsOf          time.Time        `json:"as_of"`
	From          string           `json:"from"`
	To            string           `json:"to"`
	Dimensions    []string         `json:"dimensions"`
	Periods       []PeriodReport   `json:"periods"`
	Totals        Bucket           `json:"totals"`
	Missing       []MissingCost    `json:"missing_costs"`
	Adjustments   []AdjustmentView `json:"adjustments"`
	Rules         []domain.Rule    `json:"rules"`
	Recompute     RecomputeInfo    `json:"recompute"`
}
