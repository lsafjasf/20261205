// Package rubric builds graded scoring candidates locally (no external model
// calls), validates them against overlap / evidence / observability rules, and
// computes which samples must be re-judged after a rule change.
package rubric

import (
	"fmt"

	"revieweditor/internal/model"
)

// Candidate is the local mock's proposed rubric plus any samples it could not
// bind to a level.
type Candidate struct {
	Goal           string            `json:"goal"`
	Dimensions     []model.Dimension `json:"dimensions"`
	UnboundSamples []string          `json:"unboundSamples"`
	GeneratedBy    string            `json:"generatedBy"`
}

var mockDimensions = []struct {
	id     string
	name   string
	weight float64
	levels [4]string
}{
	{
		id:     "dim_accuracy",
		name:   "内容准确性",
		weight: 0.5,
		levels: [4]string{
			"关键事实多处错误，结论与任务目标 %q 明显相悖",
			"存在若干事实偏差，仅部分回应任务目标 %q",
			"事实基本准确，能够正确回应任务目标 %q",
			"事实准确无误，完整且有依据地达成任务目标 %q",
		},
	},
	{
		id:     "dim_reasoning",
		name:   "论证充分性",
		weight: 0.3,
		levels: [4]string{
			"缺乏论证，观点之间没有可识别的推理链条，无法支撑任务目标 %q",
			"论证薄弱，论据与结论之间的关联需要读者自行补全，仅部分回应任务目标 %q",
			"论证较为充分，主要结论均有对应论据支撑，能够回应任务目标 %q",
			"论证严密，论据充分且能够主动排除反例与边界情况，完整达成任务目标 %q",
		},
	},
	{
		id:     "dim_expression",
		name:   "表达与结构",
		weight: 0.2,
		levels: [4]string{
			"结构混乱，关键信息缺失，读者无法把握围绕任务目标 %q 的主要内容",
			"结构松散，存在明显冗余或遗漏，影响对任务目标 %q 的理解",
			"结构清晰，语言通顺，围绕任务目标 %q 的关键信息组织有序",
			"结构精巧，语言精准，围绕任务目标 %q 的信息密度与可读性兼顾",
		},
	},
}

var levelNames = [4]string{"不合格", "待改进", "合格", "优秀"}

// GenerateCandidate produces a deterministic graded rubric from the task goal
// and the available positive/negative samples. Samples are distributed across
// dimensions and bands: negatives anchor low bands, positives anchor high
// bands. It is a pure local mock and never performs network I/O.
func GenerateCandidate(goal string, samples []model.Sample) Candidate {
	dims := make([]model.Dimension, 0, len(mockDimensions))
	var positives, negatives []string
	for _, sm := range samples {
		switch sm.Kind {
		case "positive":
			positives = append(positives, sm.ID)
		case "negative":
			negatives = append(negatives, sm.ID)
		}
	}

	bound := map[string]bool{}
	for di, md := range mockDimensions {
		dim := model.Dimension{ID: md.id, Name: md.name, Weight: md.weight}
		pool := negatives
		cursor := 0
		for score := 1; score <= 4; score++ {
			lvl := model.Level{
				Score:       score,
				Name:        levelNames[score-1],
				Description: fmt.Sprintf(md.levels[score-1], goal),
			}
			// High bands switch to the positive pool and restart the cursor.
			if score <= 2 {
				pool = negatives
			} else {
				pool = positives
			}
			if score == 3 {
				cursor = 0
			}
			// Prefer a sample not used by any band so coverage is maximized;
			// when every sample is already bound, fall back to round-robin
			// reuse so no level is left without evidence.
			if len(pool) > 0 {
				sid := ""
				for tried := 0; tried < len(pool); tried++ {
					candidate := pool[cursor%len(pool)]
					cursor++
					if !bound[candidate] {
						sid = candidate
						break
					}
				}
				if sid == "" {
					sid = pool[(di+score-1)%len(pool)]
				}
				lvl.Evidence = append(lvl.Evidence, sid)
				bound[sid] = true
			}
			dim.Levels = append(dim.Levels, lvl)
		}
		dims = append(dims, dim)
	}

	var unbound []string
	for _, sm := range samples {
		if !bound[sm.ID] {
			unbound = append(unbound, sm.ID)
		}
	}
	if unbound == nil {
		unbound = []string{}
	}
	return Candidate{
		Goal:           goal,
		Dimensions:     dims,
		UnboundSamples: unbound,
		GeneratedBy:    "local-mock",
	}
}
