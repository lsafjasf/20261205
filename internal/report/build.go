package report

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"costattribution/internal/adjustments"
	"costattribution/internal/budget"
	"costattribution/internal/cost"
	"costattribution/internal/domain"
	"costattribution/internal/period"
	"costattribution/internal/pricing"
	"costattribution/internal/rules"
)

var Dimensions = []string{domain.ScopeFeature, domain.ScopeTeam, domain.ScopeCustomer}

type Inputs struct {
	Events      []domain.Event
	Prices      *pricing.Catalog
	Budgets     *budget.Resolver
	Rules       *rules.Resolver
	Adjustments []domain.Adjustment
	AsOf        time.Time
}

type Builder struct {
	inputs Inputs
	engine *cost.Engine
}

func NewBuilder(inputs Inputs) (*Builder, error) {
	engine, err := cost.New(inputs.Prices, inputs.Rules)
	if err != nil {
		return nil, err
	}
	if inputs.Budgets == nil {
		return nil, fmt.Errorf("budget resolver is required")
	}
	return &Builder{inputs: inputs, engine: engine}, nil
}

func (b *Builder) Build(p period.Period) PeriodReport {
	rep := PeriodReport{
		Period:      p.Key,
		From:        p.From,
		To:          p.To,
		Totals:      newBucket(),
		Dimensions:  make(map[string]map[string]*Bucket, len(Dimensions)),
		Missing:     []MissingCost{},
		Rules:       []RuleApplication{},
		Adjustments: []AdjustmentLine{},
	}
	for _, dim := range Dimensions {
		rep.Dimensions[dim] = make(map[string]*Bucket)
	}
	ruleApps := make(map[string]*RuleApplication)
	for _, event := range b.inputs.Events {
		if !period.Contains(p, event.Timestamp) {
			continue
		}
		rep.EventCount++
		ec := b.engine.Cost(event, b.inputs.AsOf)
		rep.Totals.AddEvent(ec)
		for _, dim := range Dimensions {
			key := dimensionKey(dim, ec)
			bucket := ensureBucket(rep.Dimensions[dim], key)
			bucket.AddEvent(ec)
		}
		if !ec.Total.Known {
			rep.Missing = append(rep.Missing, missingFrom(ec))
		}
		if ec.Rule != nil {
			key := fmt.Sprintf("%s#%d", ec.Rule.ID, ec.Rule.Revision)
			app := ruleApps[key]
			if app == nil {
				app = &RuleApplication{
					RuleID:        ec.Rule.ID,
					Revision:      ec.Rule.Revision,
					Approver:      ec.Rule.Approval.Approver,
					ApprovedAt:    ec.Rule.Approval.ApprovedAt,
					EffectiveFrom: ec.Rule.EffectiveFrom,
					EffectiveTo:   ec.Rule.EffectiveTo,
				}
				ruleApps[key] = app
			}
			app.Events++
		}
	}
	b.applyAdjustments(&rep, p)
	b.attachBudgets(&rep, p)
	for _, app := range ruleApps {
		rep.Rules = append(rep.Rules, *app)
	}
	sort.Slice(rep.Rules, func(i, j int) bool {
		if rep.Rules[i].RuleID == rep.Rules[j].RuleID {
			return rep.Rules[i].Revision < rep.Rules[j].Revision
		}
		return rep.Rules[i].RuleID < rep.Rules[j].RuleID
	})
	sort.Slice(rep.Missing, func(i, j int) bool {
		if rep.Missing[i].Timestamp.Equal(rep.Missing[j].Timestamp) {
			return rep.Missing[i].EventID < rep.Missing[j].EventID
		}
		return rep.Missing[i].Timestamp.Before(rep.Missing[j].Timestamp)
	})
	return rep
}

func (b *Builder) applyAdjustments(rep *PeriodReport, p period.Period) {
	for _, a := range b.inputs.Adjustments {
		if !adjustments.Applicable(a, b.inputs.AsOf) {
			continue
		}
		delta := 0.0
		counter := ""
		switch p.Key {
		case a.TargetPeriod:
			delta = a.Amount
			counter = a.SourcePeriod
		case a.SourcePeriod:
			delta = -a.Amount
			counter = a.TargetPeriod
		default:
			continue
		}
		bucket := ensureBucket(rep.Dimensions[a.Scope], a.Key)
		if bucket.Currency != "" && bucket.Currency != a.Currency {
			rep.Warnings = append(rep.Warnings,
				fmt.Sprintf("adjustment %s currency %s does not match %s bucket currency %s",
					a.ID, a.Currency, a.Scope, bucket.Currency))
			continue
		}
		if rep.Totals.Currency != "" && rep.Totals.Currency != a.Currency {
			rep.Warnings = append(rep.Warnings,
				fmt.Sprintf("adjustment %s currency %s does not match totals currency %s",
					a.ID, a.Currency, rep.Totals.Currency))
			continue
		}
		bucket.Currency = a.Currency
		bucket.AdjustmentCost = cost.Round(bucket.AdjustmentCost + delta)
		bucket.recalc()
		rep.Totals.Currency = a.Currency
		rep.Totals.AdjustmentCost = cost.Round(rep.Totals.AdjustmentCost + delta)
		rep.Totals.recalc()
		rep.Adjustments = append(rep.Adjustments, AdjustmentLine{
			ID:            a.ID,
			Delta:         cost.Round(delta),
			CounterPeriod: counter,
			Explanation:   explanation(a),
			Approver:      a.Approval.Approver,
			ApprovedAt:    a.Approval.ApprovedAt,
		})
	}
	sort.Slice(rep.Adjustments, func(i, j int) bool { return rep.Adjustments[i].ID < rep.Adjustments[j].ID })
}

func (b *Builder) attachBudgets(rep *PeriodReport, p period.Period) {
	midpoint := p.From.Add(p.To.Sub(p.From) / 2)
	for _, dim := range Dimensions {
		for key, bucket := range rep.Dimensions[dim] {
			status := &BudgetStatus{}
			b, err := b.inputs.Budgets.At(dim, key, midpoint, b.inputs.AsOf)
			switch {
			case err == nil:
				amount := cost.Round(b.Amount)
				status.Known = true
				status.ID = b.ID
				status.Amount = &amount
				status.Currency = b.Currency
				status.Spent = bucket.TotalCost
				status.SpendComplete = bucket.Complete
				if bucket.Currency != "" && b.Currency != bucket.Currency {
					status.Known = false
					status.Amount = nil
					rep.Warnings = append(rep.Warnings,
						fmt.Sprintf("budget %s currency %s does not match %s/%s currency %s",
							b.ID, b.Currency, dim, key, bucket.Currency))
					break
				}
				if bucket.Complete {
					variance := cost.Round(bucket.TotalCost - amount)
					status.Variance = &variance
				}
			case errors.Is(err, budget.ErrNoBudget):
				status.Known = false
				status.SpendComplete = bucket.Complete
			default:
				status.Known = false
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("budget lookup %s/%s: %v", dim, key, err))
			}
			bucket.Budget = status
		}
	}
}

func newBucket() Bucket {
	return Bucket{Complete: true}
}

func ensureBucket(m map[string]*Bucket, key string) *Bucket {
	b := m[key]
	if b == nil {
		b = &Bucket{Complete: true}
		m[key] = b
	}
	return b
}

func (b *Bucket) AddEvent(ec cost.EventCost) {
	if ec.Currency != "" && b.Currency != "" && ec.Currency != b.Currency {
		b.MissingEvents++
		b.Complete = false
		addReason(b, "currency mismatch: "+ec.Currency+" vs "+b.Currency)
		return
	}
	if ec.Currency != "" {
		b.Currency = ec.Currency
	}
	if ec.Total.Known {
		b.KnownEvents++
	} else {
		b.MissingEvents++
		b.Complete = false
		for _, reason := range ec.MissingReasons {
			addReason(b, reason)
		}
	}
	if ec.Call.Known {
		b.CallCost += ec.Call.Amount
	}
	if ec.Retry.Known {
		b.RetryCost += ec.Retry.Amount
	}
	if ec.Cache.Known {
		b.CacheCost += ec.Cache.Amount
	}
	if ec.ToolCost.Known {
		b.ToolCost += ec.ToolCost.Amount
	}
	if ec.Retried {
		b.RetryAttempts++
	}
	b.ToolCalls += ec.ToolCalls
	b.CacheReadTokens += ec.CacheReadTokens
	b.CacheWriteTokens += ec.CacheWriteTokens
	if ec.Rule != nil {
		addRuleID(b, ec.Rule.ID)
	}
	b.recalc()
}

func (b *Bucket) recalc() {
	b.CallCost = cost.Round(b.CallCost)
	b.RetryCost = cost.Round(b.RetryCost)
	b.CacheCost = cost.Round(b.CacheCost)
	b.ToolCost = cost.Round(b.ToolCost)
	b.AdjustmentCost = cost.Round(b.AdjustmentCost)
	b.TotalCost = cost.Round(b.CallCost + b.RetryCost + b.CacheCost + b.ToolCost + b.AdjustmentCost)
}

func addReason(b *Bucket, reason string) {
	if reason == "" {
		return
	}
	for _, existing := range b.MissingReasons {
		if existing == reason {
			return
		}
	}
	b.MissingReasons = append(b.MissingReasons, reason)
}

func addRuleID(b *Bucket, id string) {
	for _, existing := range b.ManualRuleIDs {
		if existing == id {
			return
		}
	}
	b.ManualRuleIDs = append(b.ManualRuleIDs, id)
}

func dimensionKey(dim string, ec cost.EventCost) string {
	switch dim {
	case domain.ScopeFeature:
		return ec.Feature
	case domain.ScopeTeam:
		return ec.Team
	case domain.ScopeCustomer:
		return ec.Customer
	}
	return ""
}

func missingFrom(ec cost.EventCost) MissingCost {
	var components []string
	if !ec.Call.Known {
		components = append(components, "call")
	}
	if !ec.Retry.Known {
		components = append(components, "retry")
	}
	if !ec.Cache.Known {
		components = append(components, "cache")
	}
	if !ec.ToolCost.Known {
		components = append(components, "tool")
	}
	reason := strings.Join(ec.MissingReasons, "; ")
	if reason == "" {
		reason = "cost unavailable"
	}
	return MissingCost{
		EventID:    ec.EventID,
		Timestamp:  ec.Timestamp,
		Period:     ec.Period,
		Feature:    ec.Feature,
		Team:       ec.Team,
		Customer:   ec.Customer,
		Model:      ec.Model,
		Tool:       ec.Tool,
		Components: components,
		Reason:     reason,
	}
}

func explanation(a domain.Adjustment) string {
	if a.Explanation != "" {
		return a.Explanation
	}
	return fmt.Sprintf("%s: %s", a.Reason, a.ID)
}
