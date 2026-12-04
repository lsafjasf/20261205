package recompute

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"costattribution/internal/adjustments"
	"costattribution/internal/domain"
	"costattribution/internal/period"
	"costattribution/internal/report"
	"costattribution/internal/rules"
)

type Runner struct {
	StatePath      string
	DisablePersist bool
	Now            func() time.Time

	mu    sync.Mutex
	state State
}

func NewRunner(path string) (*Runner, error) {
	state := NewState()
	if path != "" {
		loaded, err := loadState(path)
		if err != nil {
			return nil, err
		}
		state = loaded
	}
	return &Runner{StatePath: path, state: state, Now: time.Now}, nil
}

func loadState(path string) (State, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewState(), nil
	}
	if err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		return State{}, fmt.Errorf("decode state %s: %w", path, err)
	}
	if state.SchemaVersion != StateSchemaVersion {
		return State{}, fmt.Errorf("state schema %d is unsupported", state.SchemaVersion)
	}
	if state.Periods == nil {
		state.Periods = make(map[string]PeriodSnapshot)
	}
	return state, nil
}

func (r *Runner) Analyze(in report.Inputs, from, to string) (report.Analysis, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	periods, err := period.Range(from, to)
	if err != nil {
		return report.Analysis{}, err
	}
	current, err := Capture(in)
	if err != nil {
		return report.Analysis{}, err
	}
	affectedIntervals, err := Diff(r.state.Inputs, current)
	if err != nil {
		return report.Analysis{}, err
	}
	affectedIntervals = clampIntervals(affectedIntervals, periods[0].From, periods[len(periods)-1].To)
	affectedPeriods := AffectedPeriods(affectedIntervals, periods)
	builder, err := report.NewBuilder(in)
	if err != nil {
		return report.Analysis{}, err
	}
	info := report.RecomputeInfo{
		AffectedIntervals: affectedIntervals,
		AffectedPeriods:   affectedPeriods,
	}
	now := r.now()
	for _, p := range periods {
		existing, ok := r.state.Periods[p.Key]
		fingerprint := Fingerprint(p, current)
		if ok && existing.Fingerprint == fingerprint && existing.Result.Period == p.Key {
			info.ReusedPeriods = append(info.ReusedPeriods, p.Key)
			continue
		}
		result := builder.Build(p)
		r.state.Periods[p.Key] = PeriodSnapshot{
			Period:      p.Key,
			From:        p.From,
			To:          p.To,
			Fingerprint: fingerprint,
			ComputedAt:  now,
			Result:      result,
		}
		info.RecomputedPeriods = append(info.RecomputedPeriods, p.Key)
	}
	r.state.Inputs = current
	r.state.UpdatedAt = now
	r.state.SchemaVersion = StateSchemaVersion
	if err := r.persist(); err != nil {
		return report.Analysis{}, err
	}
	analysis := report.Analysis{
		SchemaVersion: report.SchemaVersion,
		GeneratedAt:   now,
		AsOf:          in.AsOf,
		From:          from,
		To:            to,
		Dimensions:    report.Dimensions,
		Rules:         sortedRules(in.Rules),
		Recompute:     info,
		Missing:       []report.MissingCost{},
		Adjustments:   []report.AdjustmentView{},
	}
	if analysis.Rules == nil {
		analysis.Rules = []domain.Rule{}
	}
	analysis.Totals = newBucket()
	for _, p := range periods {
		snap := r.state.Periods[p.Key]
		analysis.Periods = append(analysis.Periods, snap.Result)
		mergeBucket(&analysis.Totals, snap.Result.Totals)
		analysis.Missing = append(analysis.Missing, snap.Result.Missing...)
	}
	analysis.Adjustments = adjustmentViews(in.Adjustments, periods, in.AsOf)
	return analysis, nil
}

func (r *Runner) persist() error {
	if r.DisablePersist || r.StatePath == "" {
		return nil
	}
	raw, err := json.MarshalIndent(r.state, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(r.StatePath), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(r.StatePath), ".state-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, r.StatePath)
}

func (r *Runner) now() time.Time {
	if r.Now == nil {
		return time.Now().UTC()
	}
	return r.Now().UTC()
}

func (r *Runner) SnapshotState() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

func clampIntervals(in []period.Interval, from, to time.Time) []period.Interval {
	var out []period.Interval
	for _, iv := range in {
		start, end := iv.From, iv.To
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		if start.Before(end) {
			out = append(out, period.Interval{From: start, To: end})
		}
	}
	return period.MergeIntervals(out)
}

func newBucket() report.Bucket {
	return report.Bucket{Complete: true}
}

func mergeBucket(dst *report.Bucket, src report.Bucket) {
	if dst.Currency == "" {
		dst.Currency = src.Currency
	} else if src.Currency != "" && dst.Currency != src.Currency {
		dst.Complete = false
		appendReason(dst, "currency mismatch: "+src.Currency+" vs "+dst.Currency)
	}
	dst.CallCost = round(dst.CallCost + src.CallCost)
	dst.RetryCost = round(dst.RetryCost + src.RetryCost)
	dst.CacheCost = round(dst.CacheCost + src.CacheCost)
	dst.ToolCost = round(dst.ToolCost + src.ToolCost)
	dst.AdjustmentCost = round(dst.AdjustmentCost + src.AdjustmentCost)
	dst.TotalCost = round(dst.TotalCost + src.TotalCost)
	dst.KnownEvents += src.KnownEvents
	dst.MissingEvents += src.MissingEvents
	dst.RetryAttempts += src.RetryAttempts
	dst.ToolCalls += src.ToolCalls
	dst.CacheReadTokens += src.CacheReadTokens
	dst.CacheWriteTokens += src.CacheWriteTokens
	dst.Complete = dst.Complete && src.Complete
	for _, reason := range src.MissingReasons {
		appendReason(dst, reason)
	}
	for _, id := range src.ManualRuleIDs {
		exists := false
		for _, existing := range dst.ManualRuleIDs {
			if existing == id {
				exists = true
				break
			}
		}
		if !exists {
			dst.ManualRuleIDs = append(dst.ManualRuleIDs, id)
		}
	}
}

func round(v float64) float64 {
	return math.Round(v*1_000_000) / 1_000_000
}

func appendReason(dst *report.Bucket, reason string) {
	for _, existing := range dst.MissingReasons {
		if existing == reason {
			return
		}
	}
	dst.MissingReasons = append(dst.MissingReasons, reason)
}

func sortedRules(resolver *rules.Resolver) []domain.Rule {
	if resolver == nil {
		return nil
	}
	out := append([]domain.Rule(nil), resolver.Rules...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID == out[j].ID {
			return out[i].Revision < out[j].Revision
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func adjustmentViews(list []domain.Adjustment, periods []period.Period, asOf time.Time) []report.AdjustmentView {
	keys := make(map[string]struct{}, len(periods))
	for _, p := range periods {
		keys[p.Key] = struct{}{}
	}
	var views []report.AdjustmentView
	for _, a := range list {
		if !adjustments.Applicable(a, asOf) {
			continue
		}
		if _, ok := keys[a.SourcePeriod]; !ok {
			if _, ok := keys[a.TargetPeriod]; !ok {
				continue
			}
		}
		explanation := a.Explanation
		if explanation == "" {
			explanation = a.Reason
		}
		views = append(views, report.AdjustmentView{
			ID:            a.ID,
			SourcePeriod:  a.SourcePeriod,
			TargetPeriod:  a.TargetPeriod,
			Scope:         a.Scope,
			Key:           a.Key,
			Amount:        a.Amount,
			Currency:      a.Currency,
			Reason:        a.Reason,
			Explanation:   explanation,
			EffectiveFrom: a.EffectiveFrom,
			Approval:      a.Approval,
		})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return views
}
