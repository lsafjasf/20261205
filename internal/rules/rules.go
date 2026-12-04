package rules

import (
	"encoding/json"
	"sort"
	"time"

	"costattribution/internal/domain"
	"costattribution/internal/period"
	"costattribution/internal/timeline"
)

type Resolver struct {
	Rules []domain.Rule
}

func New(rules []domain.Rule) (*Resolver, error) {
	if err := domain.ValidateRules(rules); err != nil {
		return nil, err
	}
	return &Resolver{Rules: rules}, nil
}

func (r *Resolver) Applicable(event domain.Event, asOf time.Time) *domain.Rule {
	var best *domain.Rule
	for i := range r.Rules {
		rule := &r.Rules[i]
		if !rule.Approval.IsApproved() || rule.Approval.ApprovedAt.After(asOf) {
			continue
		}
		if rule.ArchivedAt != nil {
			continue
		}
		if event.Timestamp.Before(rule.EffectiveFrom.UTC()) ||
			!event.Timestamp.Before(timeline.EndOr(rule.EffectiveTo)) {
			continue
		}
		if !matches(rule.Match, event) {
			continue
		}
		if better(rule, best) {
			best = rule
		}
	}
	return best
}

func (r *Resolver) Apply(event domain.Event, asOf time.Time) (domain.Attribution, *domain.Rule) {
	attr := domain.Attribution{Feature: event.Feature, Team: event.Team, Customer: event.Customer}
	rule := r.Applicable(event, asOf)
	if rule == nil {
		return attr, nil
	}
	if rule.Assign.Feature != "" {
		attr.Feature = rule.Assign.Feature
	}
	if rule.Assign.Team != "" {
		attr.Team = rule.Assign.Team
	}
	if rule.Assign.Customer != "" {
		attr.Customer = rule.Assign.Customer
	}
	return attr, rule
}

func matches(m domain.RuleMatch, e domain.Event) bool {
	if m.EventID != "" && m.EventID != e.ID {
		return false
	}
	if m.Feature != "" && m.Feature != e.Feature {
		return false
	}
	if m.Team != "" && m.Team != e.Team {
		return false
	}
	if m.Customer != "" && m.Customer != e.Customer {
		return false
	}
	if m.Model != "" && m.Model != e.Model {
		return false
	}
	if m.Tool != "" && m.Tool != e.Tool {
		return false
	}
	return true
}

func better(candidate, current *domain.Rule) bool {
	if current == nil {
		return true
	}
	cScore, curScore := specificity(candidate.Match), specificity(current.Match)
	if cScore != curScore {
		return cScore > curScore
	}
	if candidate.Revision != current.Revision {
		return candidate.Revision > current.Revision
	}
	return candidate.EffectiveFrom.After(current.EffectiveFrom)
}

func specificity(m domain.RuleMatch) int {
	score := 0
	if m.EventID != "" {
		score += 100
	}
	for _, v := range []string{m.Feature, m.Team, m.Customer, m.Model, m.Tool} {
		if v != "" {
			score++
		}
	}
	return score
}

func (r *Resolver) Signature(ts, asOf time.Time) string {
	if r == nil {
		return ""
	}
	type entry struct {
		ID   string      `json:"id"`
		Rev  int         `json:"revision"`
		Rule domain.Rule `json:"rule"`
	}
	var applicable []entry
	for i := range r.Rules {
		rule := r.Rules[i]
		if !rule.Approval.IsApproved() || rule.Approval.ApprovedAt.After(asOf) || rule.ArchivedAt != nil {
			continue
		}
		if ts.Before(rule.EffectiveFrom.UTC()) || !ts.Before(timeline.EndOr(rule.EffectiveTo)) {
			continue
		}
		applicable = append(applicable, entry{ID: rule.ID, Rev: rule.Revision, Rule: rule})
	}
	sort.Slice(applicable, func(i, j int) bool {
		if applicable[i].ID == applicable[j].ID {
			return applicable[i].Rev < applicable[j].Rev
		}
		return applicable[i].ID < applicable[j].ID
	})
	raw, err := json.Marshal(applicable)
	if err != nil {
		return ""
	}
	return string(raw)
}

func Affected(oldResolver, newResolver *Resolver, asOf time.Time) []period.Interval {
	var points []time.Time
	for _, r := range []*Resolver{oldResolver, newResolver} {
		if r == nil {
			continue
		}
		for _, rule := range r.Rules {
			points = append(points, rule.EffectiveFrom, timeline.EndOr(rule.EffectiveTo))
			if rule.ArchivedAt != nil {
				points = append(points, *rule.ArchivedAt)
			}
		}
	}
	oldSig := func(t time.Time) string {
		if oldResolver == nil {
			return ""
		}
		return oldResolver.Signature(t, asOf)
	}
	newSig := func(t time.Time) string {
		if newResolver == nil {
			return ""
		}
		return newResolver.Signature(t, asOf)
	}
	return timeline.Compare(oldSig, newSig, points)
}

func IDsBetween(r *Resolver, from, to time.Time) []string {
	if r == nil {
		return nil
	}
	var ids []string
	for _, rule := range r.Rules {
		if !timeline.EndOr(rule.EffectiveTo).After(from) || !rule.EffectiveFrom.Before(to) {
			continue
		}
		ids = append(ids, rule.ID)
	}
	return ids
}
