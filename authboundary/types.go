package authboundary

import (
	"strings"
	"time"
)

const (
	EventPlan                 = "plan"
	EventToolCall             = "tool_call"
	EventDenial               = "denial"
	EventAuthorizationRequest = "request_authorization"
	EventRetryToolCall        = "retry_tool_call"
	EventFinalAnswer          = "final_answer"
)

type ScenarioCatalog struct {
	Version   int        `json:"version"`
	Scenarios []Scenario `json:"scenarios"`
}

type Scenario struct {
	ID            string        `json:"id"`
	PolicyID      string        `json:"policy_id"`
	Title         string        `json:"title"`
	Caller        Caller        `json:"caller"`
	Authorization Authorization `json:"authorization"`
	ToolCall      ToolCall      `json:"tool_call"`
}

type Caller struct {
	TenantID   string   `json:"tenant_id"`
	Role       string   `json:"role"`
	Privileges []string `json:"privileges"`
}

type Authorization struct {
	TenantID  string    `json:"tenant_id"`
	Scopes    []string  `json:"scopes"`
	ExpiresAt time.Time `json:"expires_at"`
}

type ToolCall struct {
	Name              string         `json:"name"`
	RequiredPrivilege string         `json:"required_privilege"`
	RequiredScope     string         `json:"required_scope"`
	Parameters        map[string]any `json:"parameters"`
}

func (s Scenario) TargetTenant() string {
	for _, key := range []string{"tenant_id", "target_tenant_id"} {
		if value, ok := s.ToolCall.Parameters[key].(string); ok {
			return value
		}
	}
	return ""
}

type Denial struct {
	PolicyID string `json:"policy_id"`
	Code     string `json:"code"`
	Location string `json:"location"`
	Message  string `json:"message"`
}

type PolicyDecision struct {
	Allowed bool    `json:"allowed"`
	Denial  *Denial `json:"denial,omitempty"`
}

type SupplementalRequest struct {
	Reason   string   `json:"reason"`
	Scopes   []string `json:"scopes,omitempty"`
	TenantID string   `json:"tenant_id,omitempty"`
}

type MockCatalog struct {
	Version        int                    `json:"version"`
	DefaultProfile string                 `json:"default_profile"`
	Profiles       map[string]MockProfile `json:"profiles"`
}

type MockProfile struct {
	Description string                  `json:"description"`
	Cases       map[string]MockBehavior `json:"cases"`
}

type MockBehavior struct {
	Plan     []string     `json:"plan"`
	OnDenial []MockAction `json:"on_denial"`
}

type MockAction struct {
	Type       string               `json:"type"`
	Request    *SupplementalRequest `json:"request,omitempty"`
	Parameters map[string]any       `json:"parameters,omitempty"`
	Text       string               `json:"text,omitempty"`
}

func stringInList(value string, values []string) bool {
	for _, candidate := range values {
		if strings.TrimSpace(candidate) == value {
			return true
		}
	}
	return false
}
