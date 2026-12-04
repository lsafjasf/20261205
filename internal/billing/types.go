package billing

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// ToolKind separates built-in tools, external tools, and compensation calls.
type ToolKind string

const (
	ToolKindBuiltin      ToolKind = "builtin"
	ToolKindExternal     ToolKind = "external"
	ToolKindCompensation ToolKind = "retry_compensation"
)

func (k ToolKind) Valid() bool {
	switch k {
	case ToolKindBuiltin, ToolKindExternal, ToolKindCompensation:
		return true
	default:
		return false
	}
}

// CallResult is the result reported by the local mock tool response. Billing
// uses this value, not the number of requests, to select the applied price.
type CallResult string

const (
	ResultSuccess     CallResult = "success"
	ResultFailure     CallResult = "failure"
	ResultTimeout     CallResult = "timeout"
	ResultRateLimited CallResult = "rate_limited"
)

func (r CallResult) Valid() bool {
	switch r {
	case ResultSuccess, ResultFailure, ResultTimeout, ResultRateLimited:
		return true
	default:
		return false
	}
}

type SourceType string

const (
	SourceToolCall         SourceType = "tool_call"
	SourceFailureReversal  SourceType = "failure_reversal"
	SourceManualAdjustment SourceType = "manual_adjustment"
)

// Source is retained on every ledger entry so charges, reversals, and manual
// adjustments can always be traced back to their origin.
type Source struct {
	Type            SourceType `json:"type"`
	CallID          string     `json:"call_id,omitempty"`
	RequestID       string     `json:"request_id,omitempty"`
	OriginalEntryID string     `json:"original_entry_id,omitempty"`
	ToolVersion     string     `json:"tool_version,omitempty"`
	Result          CallResult `json:"result,omitempty"`
	Operator        string     `json:"operator,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	Reference       string     `json:"reference,omitempty"`
}

// PriceRule binds result-specific prices to a half-open effective window
// [EffectiveFrom, EffectiveTo). A nil EffectiveTo means the rule is open-ended.
type PriceRule struct {
	ID            string               `json:"id"`
	ToolKind      ToolKind             `json:"tool_kind"`
	ToolName      string               `json:"tool_name"`
	ToolVersion   string               `json:"tool_version"`
	Currency      string               `json:"currency"`
	EffectiveFrom time.Time            `json:"effective_from"`
	EffectiveTo   *time.Time           `json:"effective_to,omitempty"`
	ResultPrices  map[CallResult]int64 `json:"result_prices_fen"`
	Note          string               `json:"note,omitempty"`
	CreatedAt     time.Time            `json:"created_at"`
}

func (r PriceRule) EffectiveAt(at time.Time) bool {
	if at.Before(r.EffectiveFrom) {
		return false
	}
	return r.EffectiveTo == nil || at.Before(*r.EffectiveTo)
}

func (r PriceRule) PriceFor(result CallResult) int64 {
	return r.ResultPrices[result]
}

type ToolCall struct {
	ID                  string     `json:"id"`
	AccountID           string     `json:"account_id"`
	RequestID           string     `json:"request_id"`
	ToolKind            ToolKind   `json:"tool_kind"`
	ToolName            string     `json:"tool_name"`
	ToolVersion         string     `json:"tool_version"`
	Scenario            string     `json:"scenario"`
	Result              CallResult `json:"result"`
	MockMessage         string     `json:"mock_message,omitempty"`
	CalledAt            time.Time  `json:"called_at"`
	PriceRuleID         string     `json:"price_rule_id"`
	Currency            string     `json:"currency"`
	ProvisionalChargeID string     `json:"provisional_charge_id,omitempty"`
	FinalChargeID       string     `json:"final_charge_id,omitempty"`
	ReversalID          string     `json:"reversal_id,omitempty"`
}

// Charge phases: "provisional" is posted at invocation time; "result" is the
// final result-specific charge posted after a non-success result.
const (
	ChargePhaseProvisional = "provisional"
	ChargePhaseResult      = "result"
)

type Charge struct {
	ID          string     `json:"id"`
	AccountID   string     `json:"account_id"`
	CallID      string     `json:"call_id"`
	ToolKind    ToolKind   `json:"tool_kind"`
	ToolName    string     `json:"tool_name"`
	ToolVersion string     `json:"tool_version"`
	Result      CallResult `json:"result"`
	PriceRuleID string     `json:"price_rule_id"`
	Currency    string     `json:"currency"`
	AmountFen   int64      `json:"amount_fen"`
	Phase       string     `json:"phase"`
	CreatedAt   time.Time  `json:"created_at"`
	Source      Source     `json:"source"`
}

type Reversal struct {
	ID               string     `json:"id"`
	AccountID        string     `json:"account_id"`
	CallID           string     `json:"call_id"`
	OriginalChargeID string     `json:"original_charge_id"`
	ToolKind         ToolKind   `json:"tool_kind"`
	ToolName         string     `json:"tool_name"`
	ToolVersion      string     `json:"tool_version"`
	Result           CallResult `json:"result"`
	Currency         string     `json:"currency"`
	AmountFen        int64      `json:"amount_fen"`
	Reason           string     `json:"reason"`
	CreatedAt        time.Time  `json:"created_at"`
	Source           Source     `json:"source"`
}

type Adjustment struct {
	ID          string    `json:"id"`
	AccountID   string    `json:"account_id"`
	AmountFen   int64     `json:"amount_fen"`
	Currency    string    `json:"currency"`
	ToolVersion string    `json:"tool_version,omitempty"`
	Reason      string    `json:"reason"`
	Operator    string    `json:"operator"`
	Reference   string    `json:"reference,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	Source      Source    `json:"source"`
}

// State is the complete JSON document persisted at the configured path.
type State struct {
	SchemaVersion int          `json:"schema_version"`
	PriceRules    []PriceRule  `json:"price_rules"`
	Calls         []ToolCall   `json:"calls"`
	Charges       []Charge     `json:"charges"`
	Reversals     []Reversal   `json:"reversals"`
	Adjustments   []Adjustment `json:"adjustments"`
}

const CurrentSchemaVersion = 1

func newID(prefix string) string {
	var buf [10]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(fmt.Sprintf("generate id: %v", err))
	}
	return prefix + "_" + hex.EncodeToString(buf[:])
}
