package budget

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"costattribution/internal/domain"
	"costattribution/internal/period"
	"costattribution/internal/timeline"
)

var ErrNoBudget = errors.New("budget not found")

type Resolver struct {
	Budgets []domain.Budget
}

func New(budgets []domain.Budget) (*Resolver, error) {
	if err := domain.ValidateBudgets(budgets); err != nil {
		return nil, err
	}
	return &Resolver{Budgets: budgets}, nil
}

func (r *Resolver) At(scope, key string, ts time.Time, asOf time.Time) (*domain.Budget, error) {
	var selected *domain.Budget
	for i := range r.Budgets {
		b := &r.Budgets[i]
		if b.Scope != scope || b.Key != key {
			continue
		}
		if !b.Approval.IsApproved() || b.Approval.ApprovedAt.After(asOf) {
			continue
		}
		if ts.Before(b.EffectiveFrom.UTC()) || !ts.Before(timeline.EndOr(b.EffectiveTo)) {
			continue
		}
		if selected == nil || !b.EffectiveFrom.Before(selected.EffectiveFrom) ||
			(b.EffectiveFrom.Equal(selected.EffectiveFrom) && b.ID > selected.ID) {
			selected = b
		}
	}
	if selected == nil {
		return nil, fmt.Errorf("%w for %s/%s", ErrNoBudget, scope, key)
	}
	return selected, nil
}

type budgetSignature map[string]string

func (r *Resolver) Signature(ts time.Time) string {
	if r == nil {
		return ""
	}
	keys := make(map[string][2]string)
	for _, b := range r.Budgets {
		keys[b.Scope+"\x00"+b.Key] = [2]string{b.Scope, b.Key}
	}
	sorted := make([]string, 0, len(keys))
	for key := range keys {
		sorted = append(sorted, key)
	}
	sort.Strings(sorted)
	sig := budgetSignature{}
	for _, combined := range sorted {
		parts := keys[combined]
		b := r.latestAt(parts[0], parts[1], ts)
		if b == nil {
			continue
		}
		raw, err := json.Marshal(b)
		if err != nil {
			continue
		}
		sig[combined] = string(raw)
	}
	raw, err := json.Marshal(sig)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (r *Resolver) latestAt(scope, key string, ts time.Time) *domain.Budget {
	var selected *domain.Budget
	for i := range r.Budgets {
		b := &r.Budgets[i]
		if b.Scope != scope || b.Key != key {
			continue
		}
		if ts.Before(b.EffectiveFrom.UTC()) || !ts.Before(timeline.EndOr(b.EffectiveTo)) {
			continue
		}
		if selected == nil || !b.EffectiveFrom.Before(selected.EffectiveFrom) ||
			(b.EffectiveFrom.Equal(selected.EffectiveFrom) && b.ID > selected.ID) {
			selected = b
		}
	}
	return selected
}

func Affected(oldResolver, newResolver *Resolver) []period.Interval {
	points := collectPoints(oldResolver, newResolver)
	oldSig := func(t time.Time) string {
		if oldResolver == nil {
			return ""
		}
		return oldResolver.Signature(t)
	}
	newSig := func(t time.Time) string {
		if newResolver == nil {
			return ""
		}
		return newResolver.Signature(t)
	}
	return timeline.Compare(oldSig, newSig, points)
}

func collectPoints(resolvers ...*Resolver) []time.Time {
	var points []time.Time
	for _, r := range resolvers {
		if r == nil {
			continue
		}
		for _, b := range r.Budgets {
			points = append(points, b.EffectiveFrom, timeline.EndOr(b.EffectiveTo))
		}
	}
	return points
}

func IDsBetween(r *Resolver, from, to time.Time) []string {
	if r == nil {
		return nil
	}
	var ids []string
	for _, b := range r.Budgets {
		if !timeline.EndOr(b.EffectiveTo).After(from) || !b.EffectiveFrom.Before(to) {
			continue
		}
		ids = append(ids, b.ID)
	}
	return ids
}
