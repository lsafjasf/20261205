package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func ValidateEvent(e Event) error {
	if strings.TrimSpace(e.ID) == "" {
		return fmt.Errorf("event id is required")
	}
	if e.Timestamp.IsZero() {
		return fmt.Errorf("event %s: timestamp is required", e.ID)
	}
	if e.Feature == "" || e.Team == "" || e.Customer == "" {
		return fmt.Errorf("event %s: feature, team and customer are required", e.ID)
	}
	switch e.Kind {
	case KindModelCall:
		if e.Model == "" {
			return fmt.Errorf("event %s: model is required", e.ID)
		}
		if e.Usage == nil {
			return fmt.Errorf("event %s: model_call usage is missing", e.ID)
		}
		if e.Usage.InputTokens < 0 || e.Usage.OutputTokens < 0 ||
			e.Usage.CacheReadTokens < 0 || e.Usage.CacheWriteTokens < 0 {
			return fmt.Errorf("event %s: token usage must not be negative", e.ID)
		}
	case KindToolCall:
		if e.Tool == "" {
			return fmt.Errorf("event %s: tool is required", e.ID)
		}
		if e.ToolCalls == nil {
			return fmt.Errorf("event %s: tool_calls is missing", e.ID)
		}
		if *e.ToolCalls <= 0 {
			return fmt.Errorf("event %s: tool_calls must be positive", e.ID)
		}
	default:
		return fmt.Errorf("event %s: unsupported kind %q", e.ID, e.Kind)
	}
	return nil
}

func ValidateEvents(events []Event) error {
	ids := make(map[string]struct{}, len(events))
	for _, e := range events {
		if err := ValidateEvent(e); err != nil {
			return err
		}
		if _, ok := ids[e.ID]; ok {
			return fmt.Errorf("duplicate event id %q", e.ID)
		}
		ids[e.ID] = struct{}{}
	}
	return nil
}

func ValidatePriceCatalog(c PriceCatalog) error {
	if len(c.Versions) == 0 {
		return fmt.Errorf("price catalog has no versions")
	}
	ids := make(map[string]struct{}, len(c.Versions))
	for _, v := range c.Versions {
		if strings.TrimSpace(v.ID) == "" {
			return fmt.Errorf("price version id is required")
		}
		if _, ok := ids[v.ID]; ok {
			return fmt.Errorf("duplicate price version id %q", v.ID)
		}
		ids[v.ID] = struct{}{}
		if v.EffectiveFrom.IsZero() {
			return fmt.Errorf("price version %s: effective_from is required", v.ID)
		}
		if v.EffectiveTo != nil && !v.EffectiveTo.After(v.EffectiveFrom) {
			return fmt.Errorf("price version %s: effective_to must be after effective_from", v.ID)
		}
		for model, p := range v.Models {
			if p.Currency == "" {
				return fmt.Errorf("price version %s model %s: currency is required", v.ID, model)
			}
			if p.InputPer1K < 0 || p.OutputPer1K < 0 ||
				p.CacheReadPer1K < 0 || p.CacheWritePer1K < 0 {
				return fmt.Errorf("price version %s model %s: prices must not be negative", v.ID, model)
			}
		}
		for tool, p := range v.Tools {
			if p.Currency == "" {
				return fmt.Errorf("price version %s tool %s: currency is required", v.ID, tool)
			}
			if p.PerCall < 0 {
				return fmt.Errorf("price version %s tool %s: price must not be negative", v.ID, tool)
			}
		}
	}
	for i := 0; i < len(c.Versions); i++ {
		for j := i + 1; j < len(c.Versions); j++ {
			if intervalsOverlap(c.Versions[i].EffectiveFrom, c.Versions[i].EffectiveTo,
				c.Versions[j].EffectiveFrom, c.Versions[j].EffectiveTo) {
				return fmt.Errorf("price versions %s and %s overlap", c.Versions[i].ID, c.Versions[j].ID)
			}
		}
	}
	return nil
}

func ValidateBudgets(budgets []Budget) error {
	ids := make(map[string]struct{}, len(budgets))
	for _, b := range budgets {
		if b.ID == "" {
			return fmt.Errorf("budget id is required")
		}
		if _, ok := ids[b.ID]; ok {
			return fmt.Errorf("duplicate budget id %q", b.ID)
		}
		ids[b.ID] = struct{}{}
		if b.Scope != ScopeFeature && b.Scope != ScopeTeam && b.Scope != ScopeCustomer {
			return fmt.Errorf("budget %s: invalid scope %q", b.ID, b.Scope)
		}
		if b.Key == "" || b.Currency == "" {
			return fmt.Errorf("budget %s: key and currency are required", b.ID)
		}
		if b.EffectiveFrom.IsZero() {
			return fmt.Errorf("budget %s: effective_from is required", b.ID)
		}
		if b.EffectiveTo != nil && !b.EffectiveTo.After(b.EffectiveFrom) {
			return fmt.Errorf("budget %s: effective_to must be after effective_from", b.ID)
		}
		if b.Amount < 0 {
			return fmt.Errorf("budget %s: amount must not be negative", b.ID)
		}
	}
	return nil
}

func ValidateRules(rules []Rule) error {
	seen := make(map[string]struct{}, len(rules))
	for _, r := range rules {
		if r.ID == "" || r.Revision <= 0 {
			return fmt.Errorf("rule id and positive revision are required")
		}
		key := fmt.Sprintf("%s#%d", r.ID, r.Revision)
		if _, ok := seen[key]; ok {
			return fmt.Errorf("duplicate rule revision %s", key)
		}
		seen[key] = struct{}{}
		if r.EffectiveFrom.IsZero() {
			return fmt.Errorf("rule %s: effective_from is required", r.ID)
		}
		if r.EffectiveTo != nil && !r.EffectiveTo.After(r.EffectiveFrom) {
			return fmt.Errorf("rule %s: effective_to must be after effective_from", r.ID)
		}
		if r.Assign.Feature == "" && r.Assign.Team == "" && r.Assign.Customer == "" {
			return fmt.Errorf("rule %s: assignment is empty", r.ID)
		}
		if r.Match == (RuleMatch{}) {
			return fmt.Errorf("rule %s: match is empty", r.ID)
		}
	}
	return nil
}

func ValidateAdjustments(adjustments []Adjustment) error {
	ids := make(map[string]struct{}, len(adjustments))
	for _, a := range adjustments {
		if a.ID == "" {
			return fmt.Errorf("adjustment id is required")
		}
		if _, ok := ids[a.ID]; ok {
			return fmt.Errorf("duplicate adjustment id %q", a.ID)
		}
		ids[a.ID] = struct{}{}
		if a.SourcePeriod == "" || a.TargetPeriod == "" || a.SourcePeriod == a.TargetPeriod {
			return fmt.Errorf("adjustment %s: distinct source and target periods are required", a.ID)
		}
		if _, err := time.Parse("2006-01", a.SourcePeriod); err != nil {
			return fmt.Errorf("adjustment %s: invalid source_period %q", a.ID, a.SourcePeriod)
		}
		if _, err := time.Parse("2006-01", a.TargetPeriod); err != nil {
			return fmt.Errorf("adjustment %s: invalid target_period %q", a.ID, a.TargetPeriod)
		}
		if a.Scope != ScopeFeature && a.Scope != ScopeTeam && a.Scope != ScopeCustomer {
			return fmt.Errorf("adjustment %s: invalid scope %q", a.ID, a.Scope)
		}
		if a.Key == "" || a.Currency == "" || a.Reason == "" {
			return fmt.Errorf("adjustment %s: key, currency and reason are required", a.ID)
		}
		if a.Amount <= 0 {
			return fmt.Errorf("adjustment %s: amount must be positive", a.ID)
		}
		if a.EffectiveFrom.IsZero() {
			return fmt.Errorf("adjustment %s: effective_from is required", a.ID)
		}
	}
	return nil
}

func intervalsOverlap(aFrom time.Time, aTo *time.Time, bFrom time.Time, bTo *time.Time) bool {
	aEnd := maxTime()
	if aTo != nil {
		aEnd = *aTo
	}
	bEnd := maxTime()
	if bTo != nil {
		bEnd = *bTo
	}
	return aFrom.Before(bEnd) && bFrom.Before(aEnd)
}

func maxTime() time.Time {
	return time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
}

func SortEvents(events []Event) {
	sort.Slice(events, func(i, j int) bool {
		if events[i].Timestamp.Equal(events[j].Timestamp) {
			return events[i].ID < events[j].ID
		}
		return events[i].Timestamp.Before(events[j].Timestamp)
	})
}
