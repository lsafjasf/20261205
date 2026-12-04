// Package judge produces deterministic mock judgments so the same sample and
// rubric always yield the same scores without any external model.
package judge

import (
	"crypto/sha256"
	"encoding/binary"
	"sort"

	"revieweditor/internal/model"
)

// Score runs the deterministic local judge over one sample against a rubric.
func Score(sm model.Sample, r model.Rubric) (float64, []model.DimensionResult) {
	dims := append([]model.Dimension(nil), r.Dimensions...)
	sort.Slice(dims, func(i, j int) bool { return dims[i].ID < dims[j].ID })

	results := make([]model.DimensionResult, 0, len(dims))
	total := 0.0
	for _, dim := range dims {
		levels := append([]model.Level(nil), dim.Levels...)
		sort.Slice(levels, func(i, j int) bool { return levels[i].Score < levels[j].Score })
		if len(levels) == 0 {
			continue
		}
		h := sha256.New()
		_, _ = h.Write([]byte(sm.ID))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(dim.ID))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(sm.Content))
		idx := int(binary.BigEndian.Uint64(h.Sum(nil)[:8]) % uint64(len(levels)))
		picked := levels[idx]

		reason := picked.Name + "（" + levelRange(levels) + "）：" + picked.Description
		if len(picked.Evidence) > 0 {
			reason += "；参照绑定样例 " + joinIDs(picked.Evidence)
		}
		results = append(results, model.DimensionResult{
			DimensionID: dim.ID,
			Score:       picked.Score,
			Reason:      reason,
		})
		total += float64(picked.Score) * dim.Weight
	}
	return total, results
}

func levelRange(levels []model.Level) string {
	if len(levels) == 1 {
		return itoa(levels[0].Score)
	}
	return itoa(levels[0].Score) + "-" + itoa(levels[len(levels)-1].Score)
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += "、"
		}
		out += id
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
