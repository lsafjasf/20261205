package period

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

const Layout = "2006-01"

type Period struct {
	Key  string
	From time.Time
	To   time.Time
}

type Interval struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

func Parse(key string) (Period, error) {
	start, err := time.ParseInLocation(Layout, key, time.UTC)
	if err != nil {
		return Period{}, fmt.Errorf("period %q: %w", key, err)
	}
	return Period{Key: key, From: start, To: start.AddDate(0, 1, 0)}, nil
}

func Of(t time.Time) Period {
	t = t.UTC()
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return Period{Key: start.Format(Layout), From: start, To: start.AddDate(0, 1, 0)}
}

func Range(from, to string) ([]Period, error) {
	first, err := Parse(from)
	if err != nil {
		return nil, err
	}
	last, err := Parse(to)
	if err != nil {
		return nil, err
	}
	if last.From.Before(first.From) {
		return nil, errors.New("from period is after to period")
	}
	var out []Period
	for p := first; !p.From.After(last.From); p = (Period{Key: p.To.Format(Layout), From: p.To, To: p.To.AddDate(0, 1, 0)}) {
		out = append(out, p)
		if len(out) > 1200 {
			return nil, errors.New("period range exceeds 100 years")
		}
	}
	return out, nil
}

func Contains(p Period, t time.Time) bool {
	t = t.UTC()
	return !t.Before(p.From) && t.Before(p.To)
}

func Overlap(intervalFrom, intervalTo time.Time, p Period) bool {
	if intervalTo.IsZero() {
		intervalFrom = intervalFrom.UTC()
		return intervalFrom.Before(p.To)
	}
	intervalFrom = intervalFrom.UTC()
	intervalTo = intervalTo.UTC()
	return intervalFrom.Before(p.To) && intervalTo.After(p.From)
}

func SortIntervals(in []Interval) []Interval {
	sort.Slice(in, func(i, j int) bool { return in[i].From.Before(in[j].From) })
	return in
}

func MergeIntervals(in []Interval) []Interval {
	if len(in) == 0 {
		return nil
	}
	merged := []Interval{in[0]}
	for _, next := range in[1:] {
		last := &merged[len(merged)-1]
		if !next.From.After(last.To) {
			if next.To.After(last.To) {
				last.To = next.To
			}
			continue
		}
		merged = append(merged, next)
	}
	return merged
}
