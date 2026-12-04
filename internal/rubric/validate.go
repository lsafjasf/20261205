package rubric

import (
	"sort"
	"strings"

	"revieweditor/internal/model"
)

// HasErrors reports whether any finding blocks publishing.
func HasErrors(issues []model.Issue) bool {
	for _, is := range issues {
		if is.Severity == "error" {
			return true
		}
	}
	return false
}

// unobservableTerms are subjective phrases that do not describe behavior a
// reviewer can directly observe in a sample.
var unobservableTerms = []string{
	"感觉", "觉得", "好", "棒", "优秀", "不错", "高级感", "专业感",
	"氛围感", "气质", "用心", "用心程度", "有水平",
}

// Validate inspects a rubric and returns all findings. Errors block
// publishing; warnings are surfaced but allowed. sampleIndex maps sample ID to
// sample so evidence bindings can be resolved.
func Validate(r model.Rubric, sampleIndex map[string]model.Sample) []model.Issue {
	var issues []model.Issue
	if len(r.Dimensions) == 0 {
		issues = append(issues, model.Issue{
			Severity: "error", Code: "DIM_EMPTY",
			Message: "评分维度为空，至少需要一个维度",
		})
		return issues
	}

	for _, dim := range r.Dimensions {
		if strings.TrimSpace(dim.Name) == "" {
			issues = append(issues, model.Issue{
				Severity: "error", Code: "DIM_NAME_EMPTY", DimensionID: dim.ID,
				Message: "存在未命名的评分维度",
			})
		}

		// --- 等级重叠：同维度内重复分值 ---
		scoreSeen := map[int]bool{}
		for _, lvl := range dim.Levels {
			if scoreSeen[lvl.Score] {
				issues = append(issues, model.Issue{
					Severity: "error", Code: "LEVEL_SCORE_DUPLICATE",
					DimensionID: dim.ID, LevelScore: lvl.Score,
					Message: "维度 “" + dim.Name + "” 存在重复等级分值 " +
						itoa(lvl.Score) + "，等级之间发生重叠",
				})
			}
			scoreSeen[lvl.Score] = true
		}

		// --- 等级重叠：相邻等级描述词集高度重合 ---
		sorted := append([]model.Level(nil), dim.Levels...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Score < sorted[j].Score })
		for i := 1; i < len(sorted); i++ {
			sim := jaccard(sorted[i-1].Description, sorted[i].Description)
			if sim >= 0.85 {
				issues = append(issues, model.Issue{
					Severity: "warning", Code: "LEVEL_DESC_OVERLAP",
					DimensionID: dim.ID, LevelScore: sorted[i].Score,
					Message: "维度 “" + dim.Name + "” 等级 " + itoa(sorted[i-1].Score) +
						" 与 " + itoa(sorted[i].Score) + " 的描述高度重合（相似度 " +
						percent(sim) + "），评审人难以区分",
				})
			}
		}

		for _, lvl := range dim.Levels {
			// --- 不可观察描述 ---
			lower := strings.ToLower(lvl.Description)
			for _, term := range unobservableTerms {
				if strings.Contains(lower, strings.ToLower(term)) {
					issues = append(issues, model.Issue{
						Severity: "warning", Code: "DESC_UNOBSERVABLE",
						DimensionID: dim.ID, LevelScore: lvl.Score,
						Message: "维度 “" + dim.Name + "” 等级 " + itoa(lvl.Score) +
							" 使用了不可观察的主观表述 “" + term + "”，应改为可观察行为",
					})
				}
			}

			// --- 证据不足 ---
			if len(lvl.Evidence) == 0 {
				issues = append(issues, model.Issue{
					Severity: "warning", Code: "EVIDENCE_MISSING",
					DimensionID: dim.ID, LevelScore: lvl.Score,
					Message: "维度 “" + dim.Name + "” 等级 " + itoa(lvl.Score) +
						" 未绑定任何样例，评审人缺少判定依据",
				})
				continue
			}
			for _, sid := range lvl.Evidence {
				sm, ok := sampleIndex[sid]
				if !ok {
					issues = append(issues, model.Issue{
						Severity: "error", Code: "EVIDENCE_DANGLING",
						DimensionID: dim.ID, LevelScore: lvl.Score,
						Message: "绑定的样例 " + sid + " 不存在",
					})
					continue
				}
				want := "negative"
				if lvl.Score >= 3 {
					want = "positive"
				}
				if sm.Kind != want {
					issues = append(issues, model.Issue{
						Severity: "warning", Code: "EVIDENCE_KIND_MISMATCH",
						DimensionID: dim.ID, LevelScore: lvl.Score,
						Message: "维度 “" + dim.Name + "” 等级 " + itoa(lvl.Score) +
							" 绑定了" + kindLabel(sm.Kind) + "样例 " + sid +
							"，与该等级的预期证据方向不一致",
					})
				}
			}
		}
	}
	return issues
}

func kindLabel(k string) string {
	if k == "positive" {
		return "正"
	}
	return "反"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func percent(f float64) string {
	return itoa(int(f*100+0.5)) + "%"
}

// jaccard returns the token-set Jaccard similarity of two descriptions after
// stripping punctuation. CJK text is split into individual runes; ASCII words
// are kept whole.
func jaccard(a, b string) float64 {
	sa := tokenSet(a)
	sb := tokenSet(b)
	if len(sa) == 0 || len(sb) == 0 {
		return 0
	}
	inter := 0
	for tok := range sa {
		if sb[tok] {
			inter++
		}
	}
	union := len(sa) + len(sb) - inter
	return float64(inter) / float64(union)
}

func tokenSet(s string) map[string]bool {
	out := map[string]bool{}
	var ascii strings.Builder
	flush := func() {
		if ascii.Len() > 0 {
			out[ascii.String()] = true
			ascii.Reset()
		}
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			ascii.WriteRune(r)
		case r >= 0x4e00 && r <= 0x9fff:
			flush()
			out[string(r)] = true
		default:
			flush()
		}
	}
	flush()
	return out
}
