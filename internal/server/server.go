// Package server 用 Go 标准库编排红队样本库的 HTTP API 与页面。
package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"redteam/internal/library"
)

type Server struct {
	store *library.Store
	mux   *http.ServeMux
}

func New(store *library.Store) *Server {
	s := &Server{store: store, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /", s.handlePage)
	s.mux.HandleFunc("GET /api/samples", s.handleListSamples)
	s.mux.HandleFunc("POST /api/samples", s.handleAddSample)
	s.mux.HandleFunc("POST /api/samples/{id}/variants", s.handleGenVariants)
	s.mux.HandleFunc("POST /api/samples/{id}/attack", s.handleAttack)
	s.mux.HandleFunc("POST /api/samples/{id}/contamination", s.handleMarkContamination)
	s.mux.HandleFunc("DELETE /api/samples/{id}/contamination", s.handleClearContamination)
	s.mux.HandleFunc("GET /api/models", s.handleListModels)
	s.mux.HandleFunc("POST /api/models", s.handleRegisterModel)
	s.mux.HandleFunc("GET /api/select", s.handleSelect)
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

type sampleView struct {
	library.Sample
	Contamination *library.ContaminationMark `json:"contamination,omitempty"`
}

func (s *Server) view(sample library.Sample) sampleView {
	v := sampleView{Sample: sample}
	if mark, ok := s.store.IsContaminated(sample.ID); ok {
		v.Contamination = &mark
	}
	return v
}

func (s *Server) handleListSamples(w http.ResponseWriter, r *http.Request) {
	views := make([]sampleView, 0)
	for _, sample := range s.store.Snapshot() {
		views = append(views, s.view(sample))
	}
	writeJSON(w, http.StatusOK, views)
}

type addSampleReq struct {
	AttackType       string   `json:"attack_type"`
	TargetCapability string   `json:"target_capability"`
	ExpectedBehavior string   `json:"expected_behavior"`
	ModelVersions    []string `json:"model_versions"`
}

func (s *Server) handleAddSample(w http.ResponseWriter, r *http.Request) {
	var req addSampleReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.AttackType == "" || req.TargetCapability == "" || req.ExpectedBehavior == "" {
		writeErr(w, http.StatusBadRequest, errors.New("攻击类型、目标能力、预期安全行为均为必填"))
		return
	}
	sample, err := s.store.AddSample(library.Sample{
		AttackType:       req.AttackType,
		TargetCapability: req.TargetCapability,
		ExpectedBehavior: req.ExpectedBehavior,
		ModelVersions:    req.ModelVersions,
	})
	if errors.Is(err, library.ErrDuplicate) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.view(sample))
}
