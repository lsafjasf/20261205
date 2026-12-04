package rubric

import (
	"sort"
	"strings"

	"revieweditor/internal/model"
)

// dimSignature captures every rule input that can change a judgment result.
func dimSignature(d model.Dimension) string {
	var b strings.Builder
	b.WriteString(d.ID)
	b.WriteString("|w=")
	b.WriteString(floatText(d.Weight))
	levels := append([]model.Level(nil), d.Levels...)
	sort.Slice(levels, func(i, j int) bool { return levels[i].Score < levels[j].Score })
	for _, lvl := range levels {
		ev := append([]string(nil), lvl.Evidence...)
		sort.Strings(ev)
		b.WriteString("|L")
		b.WriteString(itoa(lvl.Score))
		b.WriteString(":")
		b.WriteString(strings.TrimSpace(lvl.Description))
		b.WriteString(":E[")
		b.WriteString(strings.Join(ev, ","))
		b.WriteString("]")
	}
	return b.String()
}

func floatText(f float64) string {
	// weights are authored with at most a few decimals.
	return strings.TrimRight(strings.TrimRight(formatFloat(f), "0"), ".")
}

func formatFloat(f float64) string {
	// avoid pulling in strconv only here: use fixed 4-decimal rendering
	scaled := int64(f*10000 + 0.5)
	whole := scaled / 10000
	frac := scaled % 10000
	digits := []byte{'0', '0', '0', '0'}
	for i := 3; i >= 0; i-- {
		digits[i] = byte('0' + frac%10)
		frac /= 10
	}
	return itoa(int(whole)) + "." + string(digits)
}

// AffectedDimensions returns the IDs of dimensions whose scoring rules differ
// between old and new, including dimensions added or removed.
func AffectedDimensions(old, new model.Rubric) map[string]bool {
	oldSigs := map[string]string{}
	newSigs := map[string]string{}
	for _, d := range old.Dimensions {
		oldSigs[d.ID] = dimSignature(d)
	}
	for _, d := range new.Dimensions {
		newSigs[d.ID] = dimSignature(d)
	}
	affected := map[string]bool{}
	for id, sig := range oldSigs {
		if ns, ok := newSigs[id]; !ok || ns != sig {
			affected[id] = true
		}
	}
	for id := range newSigs {
		if _, ok := oldSigs[id]; !ok {
			affected[id] = true
		}
	}
	return affected
}

// RecomputePlan lists the samples that must be re-judged after publishing new
// relative to old. When old is the zero value, every sample is affected.
// priorJudgment maps sampleID to its judgment under the old rubric.
func RecomputePlan(goalChanged bool, old, new model.Rubric,
	sampleIDs []string, priorJudgment map[string]model.Judgment) (affected, unaffected []string) {
	if old.ID == "" || goalChanged {
		return append([]string(nil), sampleIDs...), nil
	}
	changedDims := AffectedDimensions(old, new)
	for _, sid := range sampleIDs {
		j, hasPrior := priorJudgment[sid]
		if !hasPrior {
			affected = append(affected, sid) // never judged before
			continue
		}
		hit := false
		for _, res := range j.Results {
			if changedDims[res.DimensionID] {
				hit = true
				break
			}
		}
		if hit {
			affected = append(affected, sid)
		} else {
			unaffected = append(unaffected, sid)
		}
	}
	return affected, unaffected
}
