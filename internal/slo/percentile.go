package slo

import "sort"

// PercentileMs returns the nearest-rank percentile of millisecond values.
// Nearest-rank index: ceil(p/100 * N), 1-based.
func PercentileMs(values []int64, percentile int) (int64, bool) {
	n := len(values)
	if n == 0 {
		return 0, false
	}
	sorted := append([]int64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	rank := (percentile*n + 99) / 100
	if rank < 1 {
		rank = 1
	}
	if rank > n {
		rank = n
	}
	return sorted[rank-1], true
}
