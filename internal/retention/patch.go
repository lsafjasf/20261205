package retention

import (
	"fmt"
	"strings"
	"time"
)

type PolicyPatch struct {
	Revision int               `json:"revision,omitempty"`
	Reason   string            `json:"reason,omitempty"`
	Defaults *Rules            `json:"defaults,omitempty"`
	Features map[string]*Rules `json:"features,omitempty"`
	Tenants  map[string]*Rules `json:"tenants,omitempty"`
	Users    map[string]*Rules `json:"users,omitempty"`
}

// ApplyPatch merges a change document into the current policy. A nil map entry
// removes that scope override. A nil rule field inherits the previous value.
func ApplyPatch(base Policy, patch PolicyPatch, now time.Time, fallbackReason string) (Policy, error) {
	if err := patch.Validate(); err != nil {
		return Policy{}, err
	}
	next := base.Clone()
	if patch.Defaults != nil {
		next.Defaults = mergeRules(base.Defaults, *patch.Defaults)
	}
	next.Features = mergeRulesMap(base.Features, patch.Features)
	next.Tenants = mergeRulesMap(base.Tenants, patch.Tenants)
	next.Users = mergeRulesMap(base.Users, patch.Users)
	if patch.Revision > base.Revision {
		next.Revision = patch.Revision
	} else {
		next.Revision = base.Revision + 1
	}
	next.UpdatedAt = now.UTC()
	reason := strings.TrimSpace(patch.Reason)
	if reason == "" {
		reason = strings.TrimSpace(fallbackReason)
	}
	if reason == "" {
		reason = "保留策略变更"
	}
	next.Reason = reason
	if err := next.Validate(); err != nil {
		return Policy{}, err
	}
	return next, nil
}

func mergeRules(base, patch Rules) Rules {
	result := base
	if patch.Prompt != nil {
		result.Prompt = patch.Prompt
	}
	if patch.Attachment != nil {
		result.Attachment = patch.Attachment
	}
	if patch.Summary != nil {
		result.Summary = patch.Summary
	}
	if patch.Recovery != nil {
		result.Recovery = patch.Recovery
	}
	return result
}

func mergeRulesMap(base map[string]Rules, patch map[string]*Rules) map[string]Rules {
	if len(base) == 0 && len(patch) == 0 {
		return nil
	}
	result := cloneRulesMap(base)
	if result == nil {
		result = map[string]Rules{}
	}
	for key, rules := range patch {
		if rules == nil {
			delete(result, key)
			continue
		}
		result[key] = mergeRules(result[key], *rules)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func (p PolicyPatch) Validate() error {
	if p.Defaults != nil {
		if err := p.Defaults.Validate(); err != nil {
			return fmt.Errorf("defaults: %w", err)
		}
	}
	return nil
}
