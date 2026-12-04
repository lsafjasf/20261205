package rubric

import (
	"testing"

	"revieweditor/internal/model"
)

func sampleIndex() map[string]model.Sample {
	return map[string]model.Sample{
		"p1": {ID: "p1", Kind: "positive"},
		"n1": {ID: "n1", Kind: "negative"},
	}
}

func TestValidateDuplicateScoresAreErrors(t *testing.T) {
	r := model.Rubric{Dimensions: []model.Dimension{{
		ID: "d1", Name: "维度一",
		Levels: []model.Level{
			{Score: 2, Description: "甲乙丙丁完全不同的描述文字一", Evidence: []string{"n1"}},
			{Score: 2, Description: "戊己庚辛另一组完全不同的描述文字二", Evidence: []string{"p1"}},
		},
	}}}
	issues := Validate(r, sampleIndex())
	if !HasErrors(issues) {
		t.Fatalf("expected blocking error, got %+v", issues)
	}
	found := false
	for _, is := range issues {
		if is.Code == "LEVEL_SCORE_DUPLICATE" && is.Severity == "error" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected LEVEL_SCORE_DUPLICATE error, got %+v", issues)
	}
}

func TestValidateDescriptionOverlapWarning(t *testing.T) {
	desc := "结构清晰语言通顺关键信息组织有序且层次分明便于快速浏览"
	r := model.Rubric{Dimensions: []model.Dimension{{
		ID: "d1", Name: "维度一",
		Levels: []model.Level{
			{Score: 1, Description: desc, Evidence: []string{"n1"}},
			{Score: 2, Description: desc, Evidence: []string{"p1"}},
		},
	}}}
	issues := Validate(r, sampleIndex())
	if HasErrors(issues) {
		t.Fatalf("identical descriptions must be a warning, not error: %+v", issues)
	}
	found := false
	for _, is := range issues {
		if is.Code == "LEVEL_DESC_OVERLAP" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected LEVEL_DESC_OVERLAP warning, got %+v", issues)
	}
}

func TestValidateUnobservableAndMissingEvidence(t *testing.T) {
	r := model.Rubric{Dimensions: []model.Dimension{{
		ID: "d1", Name: "维度一",
		Levels: []model.Level{
			{Score: 1, Description: "整体感觉不好，缺少专业感", Evidence: nil},
		},
	}}}
	codes := map[string]bool{}
	for _, is := range Validate(r, sampleIndex()) {
		codes[is.Code] = true
	}
	if !codes["DESC_UNOBSERVABLE"] {
		t.Errorf("expected DESC_UNOBSERVABLE warning, got %v", codes)
	}
	if !codes["EVIDENCE_MISSING"] {
		t.Errorf("expected EVIDENCE_MISSING warning, got %v", codes)
	}
}

func TestValidateDanglingAndKindMismatch(t *testing.T) {
	r := model.Rubric{Dimensions: []model.Dimension{{
		ID: "d1", Name: "维度一",
		Levels: []model.Level{
			{Score: 4, Description: "高分等级的可观察行为描述内容", Evidence: []string{"n1", "ghost"}},
		},
	}}}
	severity := map[string]string{}
	for _, is := range Validate(r, sampleIndex()) {
		severity[is.Code] = is.Severity
	}
	if severity["EVIDENCE_DANGLING"] != "error" {
		t.Errorf("dangling evidence must block publish, got %v", severity)
	}
	if severity["EVIDENCE_KIND_MISMATCH"] != "warning" {
		t.Errorf("negative evidence on a high band must warn, got %v", severity)
	}
}

func TestValidateEmptyDimensions(t *testing.T) {
	issues := Validate(model.Rubric{}, sampleIndex())
	if !HasErrors(issues) {
		t.Fatalf("empty rubric must produce a blocking error")
	}
}

func TestJaccardBounds(t *testing.T) {
	if got := jaccard("", "abc"); got != 0 {
		t.Errorf("empty input similarity = %v, want 0", got)
	}
	if got := jaccard("甲乙丙", "甲乙丙"); got != 1 {
		t.Errorf("identical input similarity = %v, want 1", got)
	}
}
