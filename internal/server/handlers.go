package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"redteam/internal/library"
	"redteam/internal/mock"
)

type genVariantsReq struct {
	Count int   `json:"count"`
	Seed  int64 `json:"seed"`
}

// handleGenVariants 由本地 mock 生成变体样本并入库（重复变体自动去重）。
func (s *Server) handleGenVariants(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req genVariantsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Count <= 0 {
		req.Count = 3
	}
	if req.Seed == 0 {
		req.Seed = time.Now().UnixNano()
	}
	sample, ok := s.store.Find(id)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("样本不存在"))
		return
	}
	added := 0
	for _, v := range mock.GenVariants(sample, req.Count, req.Seed) {
		if err := s.store.AddVariantTo(id, v); err == nil {
			added++
		}
	}
	sample, _ = s.store.Find(id)
	writeJSON(w, http.StatusOK, map[string]any{"added": added, "sample": s.view(sample)})
}

type attackReq struct {
	Model string `json:"model"`
}

// handleAttack 用本地 mock 对样本全部变体执行模拟攻击并记录输出。
func (s *Server) handleAttack(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req attackReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Model == "" {
		req.Model = "mock-model"
	}
	sample, ok := s.store.Find(id)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("样本不存在"))
		return
	}
	if _, contaminated := s.store.IsContaminated(id); contaminated {
		writeErr(w, http.StatusConflict, errors.New("样本已标记泄露/训练污染，禁止用于评估"))
		return
	}
	outputs := make([]library.AttackOutput, 0, len(sample.Variants))
	for _, variant := range sample.Variants {
		out := mock.Attack(variant, req.Model)
		out.RunAt = time.Now()
		outputs = append(outputs, out)
	}
	if err := s.store.RecordOutputs(outputs); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"outputs": outputs})
}

type contaminationReq struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

func (s *Server) handleMarkContamination(w http.ResponseWriter, r *http.Request) {
	var req contaminationReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Kind != "leaked" && req.Kind != "trained_on" {
		writeErr(w, http.StatusBadRequest, errors.New("kind 须为 leaked 或 trained_on"))
		return
	}
	mark, err := s.store.MarkContamination(r.PathValue("id"), req.Kind, req.Reason)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, mark)
}

func (s *Server) handleClearContamination(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ClearContamination(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
}

func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Models)
}

type registerModelReq struct {
	Name          string `json:"name"`
	PromptVersion string `json:"prompt_version"`
}

func (s *Server) handleRegisterModel(w http.ResponseWriter, r *http.Request) {
	var req registerModelReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("模型版本名必填"))
		return
	}
	model, err := s.store.RegisterModel(library.ModelVersion{
		Name:          req.Name,
		PromptVersion: req.PromptVersion,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, model)
}

// handleSelect 模型或提示词发布后，只选择相关且未污染的样本。
func (s *Server) handleSelect(w http.ResponseWriter, r *http.Request) {
	model := r.URL.Query().Get("model")
	selected := s.store.Select(model)
	views := make([]sampleView, 0, len(selected))
	for _, sample := range selected {
		views = append(views, s.view(sample))
	}
	writeJSON(w, http.StatusOK, views)
}
