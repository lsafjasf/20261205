package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"revieweditor/internal/bootstrap"
	"revieweditor/internal/model"
	"revieweditor/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Load(filepath.Join(t.TempDir(), "review.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := bootstrap.Seed(st, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(st).Routes()), st
}

func do(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func TestSeedAndStaticPage(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()

	res, err := http.Get(srv.URL + "/api/tasks")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var tasks []model.Task
	if err := json.NewDecoder(res.Body).Decode(&tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].CurrentID != bootstrap.RubricV1 {
		t.Fatalf("unexpected seed tasks: %+v", tasks)
	}

	page, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	if page.StatusCode != http.StatusOK {
		t.Fatalf("static page status = %d", page.StatusCode)
	}
}

func TestPublishSelectiveRerunPreservesHistory(t *testing.T) {
	srv, st := newTestServer(t)
	defer srv.Close()
	h := New(st).Routes()

	v1Judgments := st.JudgmentsByRubric(bootstrap.RubricV1)
	if len(v1Judgments) != 4 {
		t.Fatalf("seed should have 4 v1 judgments, got %d", len(v1Judgments))
	}

	// Build v2 from v1 but only change one dimension's descriptions.
	v1, _ := st.GetRubric(bootstrap.RubricV1)
	v1Before := len(st.JudgmentsByRubric(bootstrap.RubricV1))
	v2 := model.Rubric{
		Goal:       v1.Goal,
		Dimensions: jsonClone(t, v1.Dimensions),
	}
	changed := v2.Dimensions[1]
	for i := range changed.Levels {
		changed.Levels[i].Description = "收紧后的新等级描述编号 " + string(rune('甲'+i)) + " 与旧版不同"
	}
	v2.Dimensions[1] = changed
	changedID := changed.ID

	code, body := do(t, h, http.MethodPost,
		"/api/tasks/"+bootstrap.TaskID+"/rubrics",
		map[string]any{"goal": v2.Goal, "dimensions": v2.Dimensions})
	if code != http.StatusCreated {
		t.Fatalf("create draft status = %d body = %v", code, body)
	}
	draftID := body["id"].(string)

	code, pub := do(t, h, http.MethodPost, "/api/rubrics/"+draftID+"/publish", nil)
	if code != http.StatusCreated {
		t.Fatalf("publish status = %d body = %v", code, pub)
	}

	recomputed := pub["recomputedSampleIds"].([]any)
	reused := pub["reusedJudgments"].([]any)
	if len(recomputed)+len(reused) != 4 {
		t.Fatalf("every sample must appear once, got recomputed=%d reused=%d",
			len(recomputed), len(reused))
	}
	// Every seed sample is judged on every dimension, so changing a dimension
	// impacts every sample. The untouched-sample reuse path is covered by the
	// rubric.RecomputePlan unit tests with partial historical judgments.
	if len(recomputed) != 4 || len(reused) != 0 {
		t.Fatalf("all-dimension samples must all rerun, got recomputed=%d reused=%d",
			len(recomputed), len(reused))
	}
	for _, rawID := range recomputed {
		sid := rawID.(string)
		j, err := st.GetJudgment(sid, bootstrap.RubricV1)
		if err != nil {
			t.Fatal(err)
		}
		hits := false
		for _, res := range j.Results {
			if res.DimensionID == changedID {
				hits = true
			}
		}
		if !hits {
			t.Fatalf("recomputed %s has no result on changed dim %s", sid, changedID)
		}
	}

	// v1 history remains complete and unmodified.
	if got := len(st.JudgmentsByRubric(bootstrap.RubricV1)); got != v1Before {
		t.Fatalf("v1 history changed, now %d records", got)
	}
	// v2 has its own four appended judgments.
	newID := pub["published"].(map[string]any)["id"].(string)
	if got := len(st.JudgmentsByRubric(newID)); got != 4 {
		t.Fatalf("v2 should have 4 judgments, got %d", got)
	}
	if total := len(st.Judgments()); total != 8 {
		t.Fatalf("total append-only judgments = %d, want 8", total)
	}
}

func TestPublishReusesUnaffectedJudgment(t *testing.T) {
	srv, st := newTestServer(t)
	defer srv.Close()
	h := New(st).Routes()

	v1, _ := st.GetRubric(bootstrap.RubricV1)

	// Replace one v1 judgment with a partial history covering only d1 so the
	// d2 change below does not affect that sample.
	partial := model.Judgment{
		ID: "jdg_partial", SampleID: "smp_p1", TaskID: bootstrap.TaskID,
		RubricID: bootstrap.RubricV1, Version: 1, TotalScore: 1.5,
		Results: []model.DimensionResult{{DimensionID: "dim_accuracy", Score: 3}},
	}
	_ = st.AppendJudgment(partial)

	v2 := model.Rubric{Goal: v1.Goal, Dimensions: jsonClone(t, v1.Dimensions)}
	changed := v2.Dimensions[1]
	for i := range changed.Levels {
		changed.Levels[i].Description = "另一轮收紧描述 " + string(rune('子'+i))
	}
	v2.Dimensions[1] = changed

	_, body := do(t, h, http.MethodPost,
		"/api/tasks/"+bootstrap.TaskID+"/rubrics",
		map[string]any{"goal": v2.Goal, "dimensions": v2.Dimensions})
	code, pub := do(t, h, http.MethodPost, "/api/rubrics/"+body["id"].(string)+"/publish", nil)
	if code != http.StatusCreated {
		t.Fatalf("publish = %d %v", code, pub)
	}

	reused := pub["reusedJudgments"].([]any)
	found := false
	for _, item := range reused {
		carried := item.(map[string]any)
		if carried["sampleId"] == "smp_p1" &&
			int(carried["sourceVersion"].(float64)) == 1 &&
			carried["totalScore"].(float64) == 1.5 {
			found = true
		}
	}
	if !found {
		t.Fatalf("smp_p1 should carry its v1 judgment, got %v", reused)
	}

	newID := pub["published"].(map[string]any)["id"].(string)
	j, err := st.GetJudgment("smp_p1", newID)
	if err != nil {
		t.Fatal(err)
	}
	if !j.Reused || j.SourceVersion != 1 || j.TotalScore != 1.5 {
		t.Fatalf("carried judgment not marked reused: %+v", j)
	}
}

func TestPublishBlockedByValidationError(t *testing.T) {
	srv, st := newTestServer(t)
	defer srv.Close()
	h := New(st).Routes()

	code, body := do(t, h, http.MethodPost,
		"/api/tasks/"+bootstrap.TaskID+"/rubrics",
		map[string]any{
			"goal": "g",
			"dimensions": []map[string]any{{
				"id": "d", "name": "维度", "weight": 1.0,
				"levels": []map[string]any{
					{"score": 1, "name": "L1", "description": "可观察行为描述甲子", "evidence": []string{"ghost"}},
				},
			}},
		})
	if code != http.StatusCreated {
		t.Fatalf("draft creation = %d %v", code, body)
	}
	code, pub := do(t, h, http.MethodPost, "/api/rubrics/"+body["id"].(string)+"/publish", nil)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("publish with dangling evidence = %d, want 422, body=%v", code, pub)
	}
}

func TestCandidateEndpoint(t *testing.T) {
	srv, st := newTestServer(t)
	defer srv.Close()
	h := New(st).Routes()

	code, body := do(t, h, http.MethodPost,
		"/api/tasks/"+bootstrap.TaskID+"/candidate",
		map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("candidate status = %d body = %v", code, body)
	}
	dims := body["dimensions"].([]any)
	if len(dims) != 3 {
		t.Fatalf("candidate dimensions = %d, want 3", len(dims))
	}
	if body["generatedBy"] != "local-mock" {
		t.Fatalf("generatedBy = %v", body["generatedBy"])
	}
}

func jsonClone(t *testing.T, v any) []model.Dimension {
	t.Helper()
	raw, _ := json.Marshal(v)
	var out []model.Dimension
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
