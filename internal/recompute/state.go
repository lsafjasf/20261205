package recompute

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"costattribution/internal/adjustments"
	"costattribution/internal/budget"
	"costattribution/internal/domain"
	"costattribution/internal/period"
	"costattribution/internal/pricing"
	"costattribution/internal/report"
	"costattribution/internal/rules"
	"costattribution/internal/timeline"
)

const StateSchemaVersion = 1
const fingerprintVersion = "engine-v1"

type EventMeta struct {
	Timestamp time.Time `json:"timestamp"`
	Hash      string    `json:"hash"`
}

type InputSnapshot struct {
	Prices      *domain.PriceCatalog `json:"prices"`
	Budgets     []domain.Budget      `json:"budgets"`
	Rules       []domain.Rule        `json:"rules"`
	Adjustments []domain.Adjustment  `json:"adjustments"`
	Events      map[string]EventMeta `json:"events"`
	AsOf        time.Time            `json:"as_of"`
}

type PeriodSnapshot struct {
	Period      string              `json:"period"`
	From        time.Time           `json:"from"`
	To          time.Time           `json:"to"`
	Fingerprint string              `json:"fingerprint"`
	ComputedAt  time.Time           `json:"computed_at"`
	Result      report.PeriodReport `json:"result"`
}

type State struct {
	SchemaVersion int                       `json:"schema_version"`
	UpdatedAt     time.Time                 `json:"updated_at"`
	Inputs        *InputSnapshot            `json:"inputs,omitempty"`
	Periods       map[string]PeriodSnapshot `json:"periods"`
}

func NewState() State {
	return State{SchemaVersion: StateSchemaVersion, Periods: make(map[string]PeriodSnapshot)}
}

func Capture(in report.Inputs) (*InputSnapshot, error) {
	var catalog *domain.PriceCatalog
	if in.Prices != nil {
		c := in.Prices.Data
		catalog = &c
	}
	var budgets []domain.Budget
	if in.Budgets != nil {
		budgets = in.Budgets.Budgets
	}
	var ruleList []domain.Rule
	if in.Rules != nil {
		ruleList = in.Rules.Rules
	}
	events := make(map[string]EventMeta, len(in.Events))
	for _, event := range in.Events {
		raw, err := json.Marshal(event)
		if err != nil {
			return nil, err
		}
		events[event.ID] = EventMeta{Timestamp: event.Timestamp.UTC(), Hash: hashBytes(raw)}
	}
	return &InputSnapshot{
		Prices:      catalog,
		Budgets:     budgets,
		Rules:       ruleList,
		Adjustments: in.Adjustments,
		Events:      events,
		AsOf:        in.AsOf.UTC(),
	}, nil
}

func Fingerprint(p period.Period, snapshot *InputSnapshot) string {
	var b strings.Builder
	b.WriteString(fingerprintVersion + "\n")
	b.WriteString("asof:" + snapshot.AsOf.Format("2006-01-02") + "\n")
	b.WriteString("events\n")
	ids := make([]string, 0, len(snapshot.Events))
	for id := range snapshot.Events {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		meta := snapshot.Events[id]
		if !period.Contains(p, meta.Timestamp) {
			continue
		}
		b.WriteString(id + ":" + meta.Hash + "\n")
	}
	if snapshot.Prices != nil {
		catalog, err := pricing.New(*snapshot.Prices)
		if err == nil {
			for _, id := range pricing.VersionIDsBetween(catalog, p.From, p.To) {
				for _, v := range snapshot.Prices.Versions {
					if v.ID == id {
						raw, _ := json.Marshal(v)
						b.WriteString("price:" + id + ":" + hashBytes(raw) + "\n")
					}
				}
			}
		}
	}
	budgetResolver, err := budget.New(snapshot.Budgets)
	if err == nil {
		for _, id := range budget.IDsBetween(budgetResolver, p.From, p.To) {
			for _, v := range snapshot.Budgets {
				if v.ID == id {
					raw, _ := json.Marshal(v)
					b.WriteString("budget:" + id + ":" + hashBytes(raw) + "\n")
				}
			}
		}
	}
	ruleResolver, err := rules.New(snapshot.Rules)
	if err == nil {
		for _, id := range rules.IDsBetween(ruleResolver, p.From, p.To) {
			for _, v := range snapshot.Rules {
				if v.ID == id {
					raw, _ := json.Marshal(v)
					b.WriteString("rule:" + id + ":" + hashBytes(raw) + "\n")
				}
			}
		}
	}
	for _, a := range snapshot.Adjustments {
		if a.SourcePeriod != p.Key && a.TargetPeriod != p.Key {
			continue
		}
		raw, _ := json.Marshal(a)
		b.WriteString("adjustment:" + a.ID + ":" + hashBytes(raw) + "\n")
	}
	return hashString(b.String())
}

func Diff(old, current *InputSnapshot) ([]period.Interval, error) {
	if old == nil {
		return []period.Interval{{From: timeline.MinTime, To: timeline.MaxTime}}, nil
	}
	var intervals []period.Interval
	if old.Prices != nil || current.Prices != nil {
		var oldCatalog, newCatalog *pricing.Catalog
		var err error
		if old.Prices != nil {
			oldCatalog, err = pricing.New(*old.Prices)
			if err != nil {
				return nil, fmt.Errorf("old prices: %w", err)
			}
		}
		if current.Prices != nil {
			newCatalog, err = pricing.New(*current.Prices)
			if err != nil {
				return nil, fmt.Errorf("new prices: %w", err)
			}
		}
		intervals = append(intervals, pricing.Affected(oldCatalog, newCatalog)...)
	}
	oldBudgets, err := budget.New(old.Budgets)
	if err != nil {
		return nil, err
	}
	curBudgets, err := budget.New(current.Budgets)
	if err != nil {
		return nil, err
	}
	intervals = append(intervals, budget.Affected(oldBudgets, curBudgets)...)
	oldRules, err := rules.New(old.Rules)
	if err != nil {
		return nil, err
	}
	curRules, err := rules.New(current.Rules)
	if err != nil {
		return nil, err
	}
	intervals = append(intervals, rules.Affected(oldRules, curRules, current.AsOf)...)
	intervals = append(intervals, adjustments.Affected(old.Adjustments, current.Adjustments)...)
	intervals = append(intervals, eventAffected(old.Events, current.Events)...)
	return period.MergeIntervals(period.SortIntervals(intervals)), nil
}

func eventAffected(old, current map[string]EventMeta) []period.Interval {
	var intervals []period.Interval
	seen := make(map[string]struct{}, len(current))
	for id, curMeta := range current {
		seen[id] = struct{}{}
		oldMeta, ok := old[id]
		if ok && oldMeta.Hash == curMeta.Hash {
			continue
		}
		intervals = append(intervals, periodInterval(curMeta.Timestamp))
		if ok {
			intervals = append(intervals, periodInterval(oldMeta.Timestamp))
		}
	}
	for id, oldMeta := range old {
		if _, ok := seen[id]; ok {
			continue
		}
		intervals = append(intervals, periodInterval(oldMeta.Timestamp))
	}
	return intervals
}

func periodInterval(t time.Time) period.Interval {
	p := period.Of(t)
	return period.Interval{From: p.From, To: p.To}
}

func AffectedPeriods(intervals []period.Interval, periods []period.Period) []string {
	var out []string
	for _, p := range periods {
		for _, iv := range intervals {
			if iv.From.Before(p.To) && p.From.Before(iv.To) {
				out = append(out, p.Key)
				break
			}
		}
	}
	return out
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hashString(s string) string {
	return hashBytes([]byte(s))
}
