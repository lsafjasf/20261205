package timeline

import (
	"sort"
	"time"

	"costattribution/internal/period"
)

var MinTime = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
var MaxTime = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)

func Compare(oldSignature, newSignature func(time.Time) string, points []time.Time) []period.Interval {
	points = normalize(points)
	var affected []period.Interval
	for i := 0; i+1 < len(points); i++ {
		from, to := points[i], points[i+1]
		if oldSignature(from) == newSignature(from) {
			continue
		}
		if len(affected) > 0 && !from.After(affected[len(affected)-1].To) {
			if to.After(affected[len(affected)-1].To) {
				affected[len(affected)-1].To = to
			}
			continue
		}
		affected = append(affected, period.Interval{From: from, To: to})
	}
	return affected
}

func normalize(points []time.Time) []time.Time {
	sorted := make([]time.Time, 0, len(points)+2)
	for _, p := range points {
		if p.IsZero() {
			continue
		}
		sorted = append(sorted, p.UTC())
	}
	sorted = append(sorted, MinTime, MaxTime)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Before(sorted[j]) })
	deduped := sorted[:0]
	for _, p := range sorted {
		if len(deduped) == 0 || !p.Equal(deduped[len(deduped)-1]) {
			deduped = append(deduped, p)
		}
	}
	return deduped
}

func EndOr(v *time.Time) time.Time {
	if v == nil {
		return MaxTime
	}
	return v.UTC()
}
