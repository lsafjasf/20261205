package rubric

import (
	"reflect"
	"sort"
	"testing"

	"revieweditor/internal/model"
)

func baseRubric() model.Rubric {
	return model.Rubric{
		ID: "r1", Goal: "目标",
		Dimensions: []model.Dimension{
			{ID: "d1", Weight: 0.5, Levels: []model.Level{
				{Score: 1, Description: "低等级描述文字甲子", Evidence: []string{"n1"}},
				{Score: 2, Description: "高等级描述文字乙丑", Evidence: []string{"p1"}},
			}},
			{ID: "d2", Weight: 0.5, Levels: []model.Level{
				{Score: 1, Description: "另一维度低等描述丙寅", Evidence: []string{"n1"}},
				{Score: 2, Description: "另一维度高等描述丁卯", Evidence: []string{"p1"}},
			}},
		},
	}
}

func TestAffectedDimensionsDetectsSingleDimensionChange(t *testing.T) {
	old := baseRubric()
	new := baseRubric()
	new.ID = "r2"
	new.Dimensions[1].Levels[0].Description = "被修改后的全新描述文字戊辰"

	got := AffectedDimensions(old, new)
	want := map[string]bool{"d2": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("affected = %v, want %v", got, want)
	}
}

func TestAffectedDimensionsDetectsAddAndRemove(t *testing.T) {
	old := baseRubric()
	new := baseRubric()
	new.Dimensions = new.Dimensions[:1]
	new.Dimensions = append(new.Dimensions, model.Dimension{
		ID: "d3", Weight: 1,
		Levels: []model.Level{{Score: 1, Description: "新增维度的描述己巳", Evidence: []string{"p1"}}},
	})
	got := AffectedDimensions(old, new)
	if !got["d2"] || !got["d3"] {
		t.Fatalf("removed and added dimensions must be affected, got %v", got)
	}
	if got["d1"] {
		t.Fatalf("unchanged d1 must not be affected, got %v", got)
	}
}

func TestRecomputePlanOnlyRerunsImpactedSamples(t *testing.T) {
	old := baseRubric()
	new := baseRubric()
	new.ID = "r2"
	new.Dimensions[1].Levels[0].Description = "变更后的描述庚午辛未"

	prior := map[string]model.Judgment{
		"s1": {SampleID: "s1", Results: []model.DimensionResult{{DimensionID: "d1"}}},
		"s2": {SampleID: "s2", Results: []model.DimensionResult{{DimensionID: "d2"}}},
	}
	affected, unaffected := RecomputePlan(false, old, new, []string{"s1", "s2"}, prior)
	sort.Strings(affected)
	if !reflect.DeepEqual(affected, []string{"s2"}) {
		t.Fatalf("affected = %v, want [s2]", affected)
	}
	if !reflect.DeepEqual(unaffected, []string{"s1"}) {
		t.Fatalf("unaffected = %v, want [s1]", unaffected)
	}
}

func TestRecomputePlanGoalChangeRerunsEverything(t *testing.T) {
	old := baseRubric()
	new := baseRubric()
	new.ID = "r2"
	prior := map[string]model.Judgment{
		"s1": {SampleID: "s1", Results: []model.DimensionResult{{DimensionID: "d1"}}},
	}
	affected, unaffected := RecomputePlan(true, old, new, []string{"s1"}, prior)
	if len(affected) != 1 || affected[0] != "s1" || len(unaffected) != 0 {
		t.Fatalf("goal change must rerun all, got affected=%v unaffected=%v", affected, unaffected)
	}
}

func TestRecomputePlanMissingPriorIsAffected(t *testing.T) {
	old := baseRubric()
	new := baseRubric()
	new.ID = "r2"
	affected, _ := RecomputePlan(false, old, new, []string{"new-sample"}, map[string]model.Judgment{})
	if len(affected) != 1 || affected[0] != "new-sample" {
		t.Fatalf("never-judged sample must be affected, got %v", affected)
	}
}
