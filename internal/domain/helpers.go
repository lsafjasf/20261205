package domain

import "time"

func CloneEntitlements(e Entitlements) Entitlements {
	return Entitlements{
		Models:        append([]string(nil), e.Models...),
		Tools:         append([]string(nil), e.Tools...),
		ContextWindow: e.ContextWindow,
		Concurrency:   e.Concurrency,
	}
}

func contains(list []string, item string) bool {
	for _, entry := range list {
		if entry == item {
			return true
		}
	}
	return false
}

func mergeUnique(lists ...[]string) []string {
	seen := map[string]bool{}
	merged := []string{}
	for _, list := range lists {
		for _, item := range list {
			if !seen[item] {
				seen[item] = true
				merged = append(merged, item)
			}
		}
	}
	return merged
}

func (g TempGrant) Active(now time.Time) bool {
	return !now.Before(g.ValidFrom) && now.Before(g.ExpiresAt)
}

func (a AccountState) ActiveGrants(now time.Time) []TempGrant {
	active := []TempGrant{}
	for _, grant := range a.Grants {
		if grant.Active(now) {
			active = append(active, grant)
		}
	}
	return active
}

func (a AccountState) EffectiveEntitlements(now time.Time) Entitlements {
	if a.Status == AccountDeactivated {
		return Entitlements{Models: []string{}, Tools: []string{}}
	}
	effective := CloneEntitlements(a.Base)
	grants := a.ActiveGrants(now)
	for _, grant := range grants {
		effective.Models = mergeUnique(effective.Models, grant.Models)
		effective.Tools = mergeUnique(effective.Tools, grant.Tools)
		if grant.ContextWindow > effective.ContextWindow {
			effective.ContextWindow = grant.ContextWindow
		}
		if grant.Concurrency > effective.Concurrency {
			effective.Concurrency = grant.Concurrency
		}
	}
	return effective
}
