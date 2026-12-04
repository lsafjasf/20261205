package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ai-degrade-ladder/internal/degrade"
)

//go:embed web/*
var webBundle embed.FS

type Server struct {
	engine      *degrade.Engine
	mock        *degrade.Mock
	archivePath string
	logger      *slog.Logger
	tickMu      sync.Mutex
}

func NewServer(engine *degrade.Engine, mock *degrade.Mock, archivePath string, logger *slog.Logger) *Server {
	return &Server{
		engine:      engine,
		mock:        mock,
		archivePath: archivePath,
		logger:      logger,
	}
}

type StatusResponse struct {
	APIVersion  string             `json:"apiVersion"`
	GeneratedAt time.Time          `json:"generatedAt"`
	Snapshot    degrade.Snapshot   `json:"snapshot"`
	Ladder      []degrade.Stage    `json:"ladder"`
	Mock        degrade.MockView   `json:"mock"`
	Policy      degrade.PolicyView `json:"recoveryPolicy"`
	ArchivePath string             `json:"archivePath"`
	Build       string             `json:"build"`
}

func (s *Server) Handler() http.Handler {
	assets, err := fs.Sub(webBundle, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/ladder", s.handleLadder)
	mux.HandleFunc("GET /api/archive", s.handleArchive)
	mux.HandleFunc("POST /api/mock/{action}", s.handleMockAction)
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(assets))))
	mux.HandleFunc("GET /", s.handleIndex)
	return s.loggingMiddleware(mux)
}

// Tick advances mock, engine and archive in one serialized operation.
func (s *Server) Tick(now time.Time) error {
	s.tickMu.Lock()
	defer s.tickMu.Unlock()
	observation := s.mock.Step(now)
	s.engine.Evaluate(observation, now)
	return degrade.WriteArchive(s.archivePath, s.engine.Snapshot(now))
}

func (s *Server) WriteCurrentArchive(now time.Time) error {
	return degrade.WriteArchive(s.archivePath, s.engine.Snapshot(now))
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	now := time.Now()
	snap := s.engine.Snapshot(now)
	s.writeJSON(w, http.StatusOK, StatusResponse{
		APIVersion:  "v1",
		GeneratedAt: now,
		Snapshot:    snap,
		Ladder:      degrade.Ladder(),
		Mock:        s.mock.View(),
		Policy:      snap.Policy,
		ArchivePath: s.archivePath,
		Build:       "go-stdlib/1.24",
	})
}

func (s *Server) handleLadder(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]any{
		"ladder":         degrade.Ladder(),
		"recoveryPolicy": degrade.DefaultPolicy().View(),
	})
}

func (s *Server) handleArchive(w http.ResponseWriter, _ *http.Request) {
	data, err := os.ReadFile(s.archivePath)
	if errors.Is(err, os.ErrNotExist) {
		if writeErr := s.WriteCurrentArchive(time.Now()); writeErr == nil {
			data, err = os.ReadFile(s.archivePath)
		}
	}
	if err != nil {
		s.logger.Error("read archive", "error", err, "path", s.archivePath)
		http.Error(w, "archive unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="`+filepath.Base(s.archivePath)+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleMockAction(w http.ResponseWriter, r *http.Request) {
	s.tickMu.Lock()
	defer s.tickMu.Unlock()

	action := r.PathValue("action")
	now := time.Now()
	switch action {
	case "drill":
		s.engine.Reset(now)
		s.mock.StartDrill(now)
	case "degrade":
		s.mock.StartDegrade(now)
	case "recover":
		s.mock.StartRecover(now)
	case "pause":
		s.mock.Pause(now)
	case "reset":
		s.engine.Reset(now)
		s.mock.Reset(now)
	default:
		s.writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "unknown action; expected drill, degrade, recover, pause or reset",
		})
		return
	}

	if err := s.WriteCurrentArchive(now); err != nil {
		s.logger.Error("write archive after action", "error", err, "action", action)
	}
	snap := s.engine.Snapshot(now)
	s.writeJSON(w, http.StatusOK, map[string]any{
		"action":   action,
		"mockMode": s.mock.View().Mode,
		"snapshot": snap,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	now := time.Now()
	snap := s.engine.Snapshot(now)
	status := "healthy"
	code := http.StatusOK
	if snap.Level > degrade.LevelNormal {
		status = "degraded"
	}
	s.writeJSON(w, code, map[string]any{
		"status": status,
		"level":  snap.Level,
		"stage":  snap.Stage.Name,
		"time":   now,
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := webBundle.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "status page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.logger.Error("encode json response", "error", err)
	}
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		s.logger.Debug("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"duration", time.Since(started).String())
	})
}
