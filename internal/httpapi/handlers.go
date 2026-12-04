// Package httpapi 暴露实验分流的 HTTP 接口，实验页同样由接口渲染。
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"experiment-split/internal/experiment"
	"experiment-split/internal/store"
)

// AppService 是 handler 依赖的应用服务能力。
type AppService interface {
	Evaluate(userID string, attrs map[string]any) (experiment.EvaluateResult, error)
	StopExperiment(id string) (*experiment.Experiment, error)
	ActiveConflicts() []experiment.ConflictNotice
}

// Store 用于读取实验清单、用户快照与历史归属。
type Store interface {
	ListExperiments() []*experiment.Experiment
	UserSnapshot(userID string) (experiment.UserSnapshot, error)
	Assignments(userID string) []experiment.Assignment
}

type Handler struct {
	service AppService
	store   Store
}

func NewHandler(service AppService, st Store) *Handler {
	return &Handler{service: service, store: st}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /experiments", h.renderPage)
	mux.HandleFunc("GET /api/experiments", h.listExperiments)
	mux.HandleFunc("GET /api/conflicts", h.listConflicts)
	mux.HandleFunc("POST /api/evaluate", h.evaluate)
	mux.HandleFunc("GET /api/users/{userID}", h.userDetail)
	mux.HandleFunc("POST /api/experiments/{experimentID}/stop", h.stopExperiment)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (h *Handler) listExperiments(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"experiments": h.store.ListExperiments(),
		"conflicts":   h.service.ActiveConflicts(),
	})
}

func (h *Handler) listConflicts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"conflicts": h.service.ActiveConflicts()})
}

type evaluateRequest struct {
	UserID string         `json:"user_id"`
	Attrs  map[string]any `json:"attrs"`
}

func (h *Handler) evaluate(w http.ResponseWriter, req *http.Request) {
	var body evaluateRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if body.UserID == "" {
		writeError(w, http.StatusBadRequest, errors.New("user_id is required"))
		return
	}
	result, err := h.service.Evaluate(body.UserID, body.Attrs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) userDetail(w http.ResponseWriter, req *http.Request) {
	userID := req.PathValue("userID")
	snapshot, err := h.store.UserSnapshot(userID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshot":    snapshot,
		"assignments": h.store.Assignments(userID),
	})
}

func (h *Handler) stopExperiment(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("experimentID")
	exp, err := h.service.StopExperiment(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, exp)
}
