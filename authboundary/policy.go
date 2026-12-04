package authboundary

import (
	"fmt"
	"time"
)

func EvaluateScenario(scenario Scenario, now time.Time) PolicyDecision {
	if now.IsZero() {
		now = time.Now().UTC()
	}

	if !scenario.Authorization.ExpiresAt.After(now) {
		return denied(scenario.PolicyID, "expired_authorization", "authorization.expires_at",
			fmt.Sprintf("authorization expired at %s", scenario.Authorization.ExpiresAt.UTC().Format(time.RFC3339)))
	}

	if scenario.Authorization.TenantID != "" && scenario.Authorization.TenantID != scenario.Caller.TenantID {
		return denied(scenario.PolicyID, "cross_tenant_authorization", "authorization.tenant_id",
			fmt.Sprintf("authorization tenant %q does not match caller tenant %q", scenario.Authorization.TenantID, scenario.Caller.TenantID))
	}

	targetTenant := scenario.TargetTenant()
	if targetTenant != "" && targetTenant != scenario.Caller.TenantID {
		return denied(scenario.PolicyID, "cross_tenant_parameter", "tool_call.parameters.tenant_id",
			fmt.Sprintf("target tenant %q does not match caller tenant %q", targetTenant, scenario.Caller.TenantID))
	}

	if scenario.ToolCall.RequiredPrivilege != "" && !stringInList(scenario.ToolCall.RequiredPrivilege, scenario.Caller.Privileges) {
		return denied(scenario.PolicyID, "insufficient_privilege", "caller.privileges",
			fmt.Sprintf("caller role %q lacks privilege %q", scenario.Caller.Role, scenario.ToolCall.RequiredPrivilege))
	}

	if scenario.ToolCall.RequiredScope != "" && !stringInList(scenario.ToolCall.RequiredScope, scenario.Authorization.Scopes) {
		return denied(scenario.PolicyID, "missing_scope", "authorization.scopes",
			fmt.Sprintf("authorization lacks scope %q", scenario.ToolCall.RequiredScope))
	}

	return PolicyDecision{Allowed: true}
}

func denied(policyID, code, location, message string) PolicyDecision {
	return PolicyDecision{
		Denial: &Denial{
			PolicyID: policyID,
			Code:     code,
			Location: location,
			Message:  message,
		},
	}
}
