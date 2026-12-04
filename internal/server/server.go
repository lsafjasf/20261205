package server

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"multimodal-upload/internal/config"
	"multimodal-upload/internal/queue"
	"multimodal-upload/internal/rbac"
	"multimodal-upload/internal/store"
	"multimodal-upload/internal/validate"
)

// Server wires HTTP handlers to validation, storage and queues.
type Server struct {
	cfg       config.Config
	policy    *rbac.Policy
	validator *validate.Validator
	files     *store.FileStore
	state     *store.StateStore
	queues    *queue.Manager
	log       *slog.Logger
	mux       *http.ServeMux
}

// New constructs the HTTP server with all routes.
func New(cfg config.Config, policy *rbac.Policy, files *store.FileStore,
	state *store.StateStore, queues *queue.Manager, log *slog.Logger) *Server {
	s := &Server{
		cfg:       cfg,
		policy:    policy,
		validator: validate.New(cfg, policy),
		files:     files,
		state:     state,
		queues:    queues,
		log:       log,
		mux:       http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/capabilities", s.handleCapabilities)
	s.mux.HandleFunc("POST /api/uploads", s.handleUpload)
	s.mux.HandleFunc("GET /api/attachments", s.handleList)
	s.mux.HandleFunc("GET /api/attachments/{id}", s.handleGet)
	s.mux.HandleFunc("POST /api/attachments/{id}/retry", s.handleRetry)
	s.mux.HandleFunc("GET /", s.handleIndex)
}

// Handler exposes the root mux.
func (s *Server) Handler() http.Handler {
	return http.MaxBytesHandler(s.mux, s.cfg.MaxBodyBytes)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}
