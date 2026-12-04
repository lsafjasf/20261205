package judge

import (
	"testing"

	"revieweditor/internal/model"
)

func rubricForTest() model.Rubric {
	return model.Rubric{
		ID: "r1",
		Dimensions: []model.Dimension{
			{ID: "d1", Name: "准确性", Weight: 0.6, Levels: []model.Level{
				{Score: 1, Name: "不合格", Description: "描述甲"},
				{Score: 2, Name: "合格", Description: "描述乙"},
			}},
			{ID: "d2", Name: "表达", Weight: 0.4, Levels: []model.Level{
				{Score: 1, Name: "不合格", Description: "描述丙"},
				{Score: 2, Name: "合格", Description: "描述丁"},
			}},
		},
	}
}

func TestScoreIsDeterministic(t *testing.T) {
	sm := model.Sample{ID: "s1", Content: "待评审的样例正文内容"}
	r := rubricForTest()

	total1, res1 := Score(sm, r)
	total2, res2 := Score(sm, r)
	if total1 != total2 || len(res1) != len(res2) {
		t.Fatalf("judge not deterministic: %v vs %v", total1, total2)
	}
	for i := range res1 {
		if res1[i].Score != res2[i].Score || res1[i].DimensionID != res2[i].DimensionID {
			t.Fatalf("dimension results differ across runs: %+v vs %+v", res1, res2)
		}
	}

	// Total equals the weighted sum of the selected level scores.
	want := 0.0
	for _, res := range res1 {
		for _, dim := range r.Dimensions {
			if dim.ID == res.DimensionID {
				want += float64(res.Score) * dim.Weight
			}
		}
	}
	if total1 != want {
		t.Fatalf("total %v != weighted sum %v", total1, want)
	}
}

func TestScoreChangesWithContent(t *testing.T) {
	r := rubricForTest()
	_, a := Score(model.Sample{ID: "s1", Content: "第一段完全不同的样例正文内容甲乙丙"}, r)
	_, b := Score(model.Sample{ID: "s1", Content: "第二段截然不同的样例正文内容丁戊己"}, r)
	diff := false
	for i := range a {
		if a[i].Score != b[i].Score {
			diff = true
		}
	}
	if !diff {
		t.Fatalf("expected different content to potentially change scores, got %+v and %+v", a, b)
	}
}
