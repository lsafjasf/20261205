// Package server exposes the annotation workspace, image bytes and a
// verifiable service registry over net/http.
package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"time"

	"imageannotation/internal/service"
)

type Server struct {
	service  *service.Service
	assets   fs.FS
	index    []byte
	services []byte
	logger   *log.Logger
	now      func() time.Time
}

func New(svc *service.Service, assets fs.FS, logger *log.Logger) (http.Handler, error) {
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		return nil, fmt.Errorf("读取标注页: %w", err)
	}
	services, err := fs.ReadFile(assets, "services.html")
	if err != nil {
		return nil, fmt.Errorf("读取服务清单页: %w", err)
	}
	if logger == nil {
		logger = log.New(noopWriter{}, "", 0)
	}
	s := &Server{
		service:  svc,
		assets:   assets,
		index:    index,
		services: services,
		logger:   logger,
		now:      time.Now,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /services", s.handleServicesPage)
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServerFS(assets)))
	mux.HandleFunc("GET /api/catalog", s.handleCatalog)
	mux.HandleFunc("GET /api/images/{imageID}", s.handleWorkspace)
	mux.HandleFunc("POST /api/images/{imageID}/recognize", s.handleRecognize)
	mux.HandleFunc("PATCH /api/images/{imageID}/regions/{regionID}", s.handleRegionMutation)
	mux.HandleFunc("POST /api/images/{imageID}/version", s.handleActivateVersion)
	mux.HandleFunc("GET /api/images/{imageID}/versions/{version}/image", s.handleImage)
	mux.HandleFunc("GET /api/services", s.handleServiceRegistry)
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /healthz", s.handleLiveness)
	return s.middleware(mux), nil
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return s.recoverer(s.logRequests(s.securityHeaders(next)))
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				s.logger.Printf("panic %s %s: %v", r.Method, r.URL.Path, value)
				writeAPIError(w, http.StatusInternalServerError, "internal_error", "服务内部错误", "")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *responseRecorder) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseRecorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &responseRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		s.logger.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), status, time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.index)
}

func (s *Server) handleServicesPage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.services)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		_ = err
	}
}

type apiErrorEnvelope struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code           string `json:"code"`
	Message        string `json:"message"`
	CurrentVersion string `json:"currentVersion,omitempty"`
}

func writeAPIError(w http.ResponseWriter, status int, code, message, currentVersion string) {
	writeJSON(w, status, apiErrorEnvelope{Error: apiError{
		Code:           code,
		Message:        message,
		CurrentVersion: currentVersion,
	}})
}

type noopWriter struct{}

func (noopWriter) Write(data []byte) (int, error) { return len(data), nil }
