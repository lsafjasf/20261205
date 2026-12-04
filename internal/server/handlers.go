// Package server exposes the rule editor over HTTP using only the Go standard
// library and serves the static review-rule page.
package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"revieweditor/internal/model"
	"revieweditor/internal/store"
)

type Server struct {
	store *store.Store
	now   func() time.Time
}

func New(st *store.Store) *Server {
	return &Server{store: st, now: time.Now}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/tasks", s.getTasks)
	mux.HandleFunc("GET /api/samples", s.listSamples)
	mux.HandleFunc("POST /api/samples", s.createSample)
	mux.HandleFunc("PUT /api/samples/{id}", s.updateSample)
	mux.HandleFunc("DELETE /api/samples/{id}", s.deleteSample)
	mux.HandleFunc("GET /api/tasks/{taskID}/rubrics", s.listRubrics)
	mux.HandleFunc("GET /api/rubrics/{id}", s.getRubric)
	mux.HandleFunc("POST /api/tasks/{taskID}/candidate", s.generateCandidate)
	mux.HandleFunc("POST /api/tasks/{taskID}/rubrics", s.saveDraft)
	mux.HandleFunc("PUT /api/rubrics/{id}", s.updateDraft)
	mux.HandleFunc("POST /api/rubrics/{id}/validate", s.validateRubric)
	mux.HandleFunc("POST /api/rubrics/{id}/publish", s.publish)
	mux.HandleFunc("GET /api/rubrics/{id}/judgments", s.listJudgments)
	staticHandler, err := staticHandler()
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", staticHandler)
	return mux
}

func (s *Server) timestamp() string {
	return s.now().UTC().Format(time.RFC3339)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (s *Server) sampleIndex() map[string]model.Sample {
	idx := map[string]model.Sample{}
	for _, sm := range s.store.Samples() {
		idx[sm.ID] = sm
	}
	return idx
}

func (s *Server) getTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Tasks())
}

func (s *Server) listSamples(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Samples())
}

type sampleRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Kind    string `json:"kind"`
}

func (req sampleRequest) valid() bool {
	return strings.TrimSpace(req.Title) != "" &&
		strings.TrimSpace(req.Content) != "" &&
		(req.Kind == "positive" || req.Kind == "negative")
}

func (s *Server) createSample(w http.ResponseWriter, r *http.Request) {
	var req sampleRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	if !req.valid() {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "标题、内容不能为空，且 kind 必须是 positive 或 negative")
		return
	}
	sm := model.Sample{
		ID:        s.nextSampleID(),
		Title:     strings.TrimSpace(req.Title),
		Content:   strings.TrimSpace(req.Content),
		Kind:      req.Kind,
		CreatedAt: s.timestamp(),
	}
	if err := s.store.UpsertSample(sm); err != nil {
		writeError(w, http.StatusInternalServerError, "STORE", err.Error())
		return
	}
	tasks := s.store.Tasks()
	if len(tasks) > 0 {
		t := tasks[0]
		t.SampleOrder = append(t.SampleOrder, sm.ID)
		t.UpdatedAt = s.timestamp()
		_ = s.store.UpsertTask(t)
	}
	writeJSON(w, http.StatusCreated, sm)
}

func (s *Server) updateSample(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sm, err := s.store.GetSample(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "样例不存在")
		return
	}
	var req sampleRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	if !req.valid() {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "标题、内容不能为空，且 kind 必须是 positive 或 negative")
		return
	}
	sm.Title = strings.TrimSpace(req.Title)
	sm.Content = strings.TrimSpace(req.Content)
	sm.Kind = req.Kind
	if err := s.store.UpsertSample(sm); err != nil {
		writeError(w, http.StatusInternalServerError, "STORE", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sm)
}

func (s *Server) deleteSample(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.DeleteSample(id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "样例不存在")
	case errors.Is(err, store.SampleBound):
		writeError(w, http.StatusConflict, "SAMPLE_BOUND", "该样例已绑定到评分等级，请先解除绑定再删除")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "STORE", err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) nextSampleID() string {
	max := 0
	for _, sm := range s.store.Samples() {
		n := trailingInt(sm.ID)
		if n > max {
			max = n
		}
	}
	return "smp_" + pad3(max+1)
}

func pad3(n int) string {
	digits := []byte{'0', '0', '0'}
	for i := 2; i >= 0; i-- {
		digits[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			break
		}
	}
	return string(digits)
}

func trailingInt(id string) int {
	idx := strings.LastIndexAny(id, "_")
	if idx < 0 {
		return 0
	}
	n := 0
	for _, r := range id[idx+1:] {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func (s *Server) listJudgments(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.JudgmentsByRubric(r.PathValue("id")))
}
