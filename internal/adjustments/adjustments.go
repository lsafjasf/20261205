package adjustments

import (
	"encoding/json"
	"time"

	"costattribution/internal/domain"
	"costattribution/internal/period"
)

func Applicable(a domain.Adjustment, asOf time.Time) bool {
	if !a.Approval.IsApproved() || a.Approval.ApprovedAt.After(asOf) {
		return false
	}
	if a.ArchivedAt != nil {
		return false
	}
	return !a.EffectiveFrom.After(asOf)
}

func ApplicableList(list []domain.Adjustment, asOf time.Time) []domain.Adjustment {
	var out []domain.Adjustment
	for _, a := range list {
		if Applicable(a, asOf) {
			out = append(out, a)
		}
	}
	return out
}

func Affected(oldList, newList []domain.Adjustment) []period.Interval {
	oldByID := make(map[string]string, len(oldList))
	for _, a := range oldList {
		raw, _ := json.Marshal(a)
		oldByID[a.ID] = string(raw)
	}
	seen := make(map[string]struct{}, len(newList))
	var intervals []period.Interval
	addPeriods := func(a domain.Adjustment) {
		for _, key := range []string{a.SourcePeriod, a.TargetPeriod} {
			p, err := period.Parse(key)
			if err != nil {
				continue
			}
			intervals = append(intervals, period.Interval{From: p.From, To: p.To})
		}
	}
	for _, a := range newList {
		seen[a.ID] = struct{}{}
		raw, _ := json.Marshal(a)
		if oldByID[a.ID] != string(raw) {
			addPeriods(a)
		}
	}
	for _, a := range oldList {
		if _, ok := seen[a.ID]; !ok {
			addPeriods(a)
		}
	}
	return period.MergeIntervals(period.SortIntervals(intervals))
}
