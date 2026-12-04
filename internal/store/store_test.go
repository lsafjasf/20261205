package store

import (
	"path/filepath"
	"testing"

	"revieweditor/internal/model"
)

func TestAtomicPersistAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "review.json")
	st, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	sm := model.Sample{ID: "s1", Title: "样例", Kind: "positive", Content: "内容"}
	if err := st.UpsertSample(sm); err != nil {
		t.Fatal(err)
	}

	reloaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reloaded.GetSample("s1")
	if err != nil || got.Title != "样例" {
		t.Fatalf("reload failed: %+v err=%v", got, err)
	}
}

func TestJudgmentsAreAppendOnly(t *testing.T) {
	st, _ := Load(filepath.Join(t.TempDir(), "review.json"))
	j1 := model.Judgment{ID: "j1", SampleID: "s1", RubricID: "r1", Version: 1, TotalScore: 2.5}
	j2 := model.Judgment{ID: "j2", SampleID: "s1", RubricID: "r2", Version: 2, TotalScore: 3.0}
	if err := st.AppendJudgment(j1); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendJudgment(j2); err != nil {
		t.Fatal(err)
	}
	all := st.Judgments()
	if len(all) != 2 || all[0].ID != "j1" || all[1].ID != "j2" {
		t.Fatalf("history must accumulate, got %+v", all)
	}
	// The first judgment remains untouched after a newer one is recorded.
	if first, _ := st.GetJudgment("s1", "r1"); first.TotalScore != 2.5 {
		t.Fatalf("historical judgment overwritten: %+v", first)
	}
}

func TestPublishedRubricIsImmutable(t *testing.T) {
	st, _ := Load(filepath.Join(t.TempDir(), "review.json"))
	r := model.Rubric{ID: "r1", TaskID: "t1", Version: 1, Status: "draft"}
	if err := st.UpsertRubric(r); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublishRubric("r1", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	r.Status = "draft"
	if err := st.UpsertRubric(r); err == nil {
		t.Fatal("overwriting a published rubric must be rejected")
	}
}

func TestDeleteBoundSampleRejected(t *testing.T) {
	st, _ := Load(filepath.Join(t.TempDir(), "review.json"))
	_ = st.UpsertSample(model.Sample{ID: "s1", Kind: "positive"})
	_ = st.UpsertRubric(model.Rubric{
		ID: "r1",
		Dimensions: []model.Dimension{{
			ID: "d1", Levels: []model.Level{{Score: 1, Evidence: []string{"s1"}}},
		}},
	})
	if err := st.DeleteSample("s1"); err == nil {
		t.Fatal("deleting a bound sample must be rejected")
	}
	if _, err := st.GetSample("s1"); err != nil {
		t.Fatalf("bound sample must still exist: %v", err)
	}
}

func TestNextRubricVersion(t *testing.T) {
	st, _ := Load(filepath.Join(t.TempDir(), "review.json"))
	_ = st.UpsertRubric(model.Rubric{ID: "r1", TaskID: "t1", Version: 1})
	_ = st.UpsertRubric(model.Rubric{ID: "r2", TaskID: "t1", Version: 2})
	_ = st.UpsertRubric(model.Rubric{ID: "r3", TaskID: "other", Version: 9})
	if got := st.NextRubricVersion("t1"); got != 3 {
		t.Fatalf("next version = %d, want 3", got)
	}
}
