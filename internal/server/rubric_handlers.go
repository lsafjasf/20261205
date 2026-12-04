package server

import (
	"net/http"
	"sort"

	"revieweditor/internal/judge"
	"revieweditor/internal/model"
	"revieweditor/internal/rubric"
)

// normalizeRubric guarantees non-nil evidence/issue slices and stable level
// order so API output and change detection behave deterministically.
func normalizeRubric(rb *model.Rubric) {
	if rb.Issues == nil {
		rb.Issues = []model.Issue{}
	}
	for di := range rb.Dimensions {
		for li := range rb.Dimensions[di].Levels {
			if rb.Dimensions[di].Levels[li].Evidence == nil {
				rb.Dimensions[di].Levels[li].Evidence = []string{}
			}
		}
		sort.Slice(rb.Dimensions[di].Levels, func(i, j int) bool {
			return rb.Dimensions[di].Levels[i].Score < rb.Dimensions[di].Levels[j].Score
		})
	}
}

func (s *Server) listRubrics(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	if _, err := s.store.GetTask(taskID); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "任务不存在")
		return
	}
	writeJSON(w, http.StatusOK, s.store.RubricsByTask(taskID))
}

func (s *Server) getRubric(w http.ResponseWriter, r *http.Request) {
	rb, err := s.store.GetRubric(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "规则不存在")
		return
	}
	writeJSON(w, http.StatusOK, rb)
}

type candidateRequest struct {
	Goal      string   `json:"goal"`
	SampleIDs []string `json:"sampleIds"`
}

func (s *Server) generateCandidate(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	task, err := s.store.GetTask(taskID)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "任务不存在")
		return
	}
	var req candidateRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	goal := req.Goal
	if goal == "" {
		goal = task.Goal
	}

	all := s.sampleIndex()
	var chosen []model.Sample
	if len(req.SampleIDs) == 0 {
		chosen = s.store.Samples()
	} else {
		for _, id := range req.SampleIDs {
			sm, ok := all[id]
			if !ok {
				writeError(w, http.StatusBadRequest, "SAMPLE_NOT_FOUND", "样例不存在："+id)
				return
			}
			chosen = append(chosen, sm)
		}
	}
	candidate := rubric.GenerateCandidate(goal, chosen)
	writeJSON(w, http.StatusOK, candidate)
}

type draftRequest struct {
	Goal       string            `json:"goal"`
	Dimensions []model.Dimension `json:"dimensions"`
}

func (s *Server) saveDraft(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	task, err := s.store.GetTask(taskID)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "任务不存在")
		return
	}
	var req draftRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	goal := req.Goal
	if goal == "" {
		goal = task.Goal
	}
	version := s.store.NextRubricVersion(taskID)
	ts := s.timestamp()
	rb := model.Rubric{
		ID:         rubricID(version),
		TaskID:     taskID,
		Version:    version,
		Goal:       goal,
		Dimensions: req.Dimensions,
		Status:     "draft",
		CreatedAt:  ts,
		UpdatedAt:  ts,
	}
	normalizeRubric(&rb)
	rb.Issues = rubric.Validate(rb, s.sampleIndex())
	if err := s.store.UpsertRubric(rb); err != nil {
		writeError(w, http.StatusInternalServerError, "STORE", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rb)
}

func (s *Server) updateDraft(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rb, err := s.store.GetRubric(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "规则不存在")
		return
	}
	if rb.Status == "published" {
		writeError(w, http.StatusConflict, "IMMUTABLE", "已发布版本不可修改，请基于它创建新版本")
		return
	}
	var req draftRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	if req.Goal != "" {
		rb.Goal = req.Goal
	}
	rb.Dimensions = req.Dimensions
	rb.UpdatedAt = s.timestamp()
	normalizeRubric(&rb)
	rb.Issues = rubric.Validate(rb, s.sampleIndex())
	if err := s.store.UpsertRubric(rb); err != nil {
		writeError(w, http.StatusInternalServerError, "STORE", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rb)
}

func (s *Server) validateRubric(w http.ResponseWriter, r *http.Request) {
	rb, err := s.store.GetRubric(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "规则不存在")
		return
	}
	issues := rubric.Validate(rb, s.sampleIndex())
	if issues == nil {
		issues = []model.Issue{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"issues":    issues,
		"hasErrors": rubric.HasErrors(issues),
	})
}

type publishResult struct {
	Published    model.Rubric     `json:"published"`
	Recomputed   []string         `json:"recomputedSampleIds"`
	Reused       []reusedCarry    `json:"reusedJudgments"`
	NewJudgments []model.Judgment `json:"newJudgments"`
	AffectedDims []string         `json:"affectedDimensionIds"`
	GoalChanged  bool             `json:"goalChanged"`
}

type reusedCarry struct {
	SampleID      string  `json:"sampleId"`
	JudgmentID    string  `json:"judgmentId"`
	SourceVersion int     `json:"sourceVersion"`
	TotalScore    float64 `json:"totalScore"`
}

func (s *Server) publish(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rb, err := s.store.GetRubric(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "规则不存在")
		return
	}
	if rb.Status == "published" {
		writeError(w, http.StatusConflict, "IMMUTABLE", "该版本已发布，不能重复发布")
		return
	}

	issues := rubric.Validate(rb, s.sampleIndex())
	if rubric.HasErrors(issues) {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR",
			"存在阻断发布的错误，请先修复等级重叠或失效证据")
		return
	}
	rb.Issues = issues
	normalizeRubric(&rb)

	task, _ := s.store.GetTask(rb.TaskID)
	var previous model.Rubric
	if task.CurrentID != "" {
		previous, _ = s.store.GetRubric(task.CurrentID)
	}

	goalChanged := previous.ID != "" && previous.Goal != rb.Goal
	affectedSet := map[string]bool{}
	if previous.ID != "" {
		for dimID := range rubric.AffectedDimensions(previous, rb) {
			affectedSet[dimID] = true
		}
	}

	prior := map[string]model.Judgment{}
	if previous.ID != "" {
		for _, j := range s.store.JudgmentsByRubric(previous.ID) {
			prior[j.SampleID] = j
		}
	}

	sampleIDs := task.SampleOrder
	allSamples := s.sampleIndex()
	if len(sampleIDs) == 0 {
		for sid := range allSamples {
			sampleIDs = append(sampleIDs, sid)
		}
	}

	affected, unaffected := rubric.RecomputePlan(
		goalChanged, previous, rb, sampleIDs, prior)

	published, err := s.store.PublishRubric(rb.ID, s.timestamp())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "STORE", err.Error())
		return
	}

	result := publishResult{
		Published:    published,
		GoalChanged:  goalChanged,
		Recomputed:   []string{},
		NewJudgments: []model.Judgment{},
		Reused:       []reusedCarry{},
		AffectedDims: []string{},
	}
	for dimID := range affectedSet {
		result.AffectedDims = append(result.AffectedDims, dimID)
	}
	sort.Strings(result.AffectedDims)

	for _, sid := range affected {
		sm, ok := allSamples[sid]
		if !ok {
			continue
		}
		total, results := judge.Score(sm, published)
		j := model.Judgment{
			ID:            "jdg_" + padSeq(s.store.NextJudgmentSeq()),
			SampleID:      sid,
			TaskID:        rb.TaskID,
			RubricID:      published.ID,
			Version:       published.Version,
			TotalScore:    round2(total),
			Results:       results,
			Reused:        false,
			SourceVersion: published.Version,
			CreatedAt:     s.timestamp(),
		}
		if err := s.store.AppendJudgment(j); err != nil {
			writeError(w, http.StatusInternalServerError, "STORE", err.Error())
			return
		}
		result.NewJudgments = append(result.NewJudgments, j)
		result.Recomputed = append(result.Recomputed, sid)
	}

	for _, sid := range unaffected {
		old := prior[sid]
		j := model.Judgment{
			ID:            "jdg_" + padSeq(s.store.NextJudgmentSeq()),
			SampleID:      sid,
			TaskID:        rb.TaskID,
			RubricID:      published.ID,
			Version:       published.Version,
			TotalScore:    old.TotalScore,
			Results:       old.Results,
			Reused:        true,
			SourceVersion: old.Version,
			CreatedAt:     s.timestamp(),
		}
		if err := s.store.AppendJudgment(j); err != nil {
			writeError(w, http.StatusInternalServerError, "STORE", err.Error())
			return
		}
		result.Reused = append(result.Reused, reusedCarry{
			SampleID: sid, JudgmentID: j.ID,
			SourceVersion: j.SourceVersion, TotalScore: j.TotalScore,
		})
	}

	writeJSON(w, http.StatusCreated, result)
}

func rubricID(version int) string {
	return "rubric_" + padSeq(version)
}

func padSeq(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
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

func round2(f float64) float64 {
	return float64(int64(f*100+0.5)) / 100
}
