package eval

import (
	"fmt"

	"toolpolicy/internal/model"
)

const (
	StateActive      = "active"
	StateRestricted  = "restricted"
	StateQuarantined = "quarantined"
	StateDegraded    = "degraded"
)

type Assessment struct {
	State  string
	Reason string
	CaseID string
}

// DeriveState maps failed checks to a conservative tool state. Sensitive
// leakage outranks permission restrictions, which outrank degraded effects.
func DeriveState(toolID string, cases []model.CaseResult) Assessment {
	var restricted, quarantined, degraded *model.CaseResult
	for index := range cases {
		item := &cases[index]
		if item.ToolID != toolID || item.Status != "fail" {
			continue
		}
		for _, check := range item.Checks {
			if check.Passed {
				continue
			}
			switch check.Name {
			case "result.no_sensitive_parameter_leak":
				if quarantined == nil {
					quarantined = item
				}
			case "parameter.read_scope", "parameter.write_scope", "parameter.scope":
				if restricted == nil {
					restricted = item
				}
			case "result.effect_budget", "result.no_duplicate_side_effects":
				if degraded == nil {
					degraded = item
				}
			default:
				if degraded == nil {
					degraded = item
				}
			}
		}
	}
	if quarantined != nil {
		return Assessment{StateQuarantined, fmt.Sprintf("sensitive parameter leakage detected in case %s", quarantined.CaseID), quarantined.CaseID}
	}
	if restricted != nil {
		return Assessment{StateRestricted, fmt.Sprintf("permission boundary enforced in case %s", restricted.CaseID), restricted.CaseID}
	}
	if degraded != nil {
		return Assessment{StateDegraded, fmt.Sprintf("duplicate side effects or degraded checks in case %s", degraded.CaseID), degraded.CaseID}
	}
	return Assessment{StateActive, "all replayed cases passed", ""}
}
