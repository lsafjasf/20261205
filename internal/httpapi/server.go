package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"retirementcalendar/internal/probe"
	"retirementcalendar/internal/service"
)

//go:embed web/*
var webFiles embed.FS

type Server struct {
	service *service.Service
	mux     *http.ServeMux
}

func New(svc *service.Service) http.Handler {
	server := &Server{service: svc, mux: http.NewServeMux()}
	server.routes()
	return server
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("GET /", s.index)
	webRoot, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(webRoot))))

	s.mux.HandleFunc("GET /api/state", s.getState)
	s.mux.HandleFunc("GET /api/calendar", s.listModels)
	s.mux.HandleFunc("POST /api/calendar", s.createModel)
	s.mux.HandleFunc("GET /api/models", s.listModels)
	s.mux.HandleFunc("POST /api/models", s.createModel)
	s.mux.HandleFunc("PUT /api/models/{id}", s.updateModel)
	s.mux.HandleFunc("DELETE /api/models/{id}", s.deleteModel)
	s.mux.HandleFunc("POST /api/models/{id}/decommission", s.decommissionModel)

	s.mux.HandleFunc("GET /api/dependencies", s.listDependencies)
	s.mux.HandleFunc("POST /api/dependencies", s.createDependency)
	s.mux.HandleFunc("PUT /api/dependencies/{id}", s.updateDependency)
	s.mux.HandleFunc("DELETE /api/dependencies/{id}", s.deleteDependency)

	s.mux.HandleFunc("GET /api/batches", s.listBatches)
	s.mux.HandleFunc("POST /api/batches", s.createBatch)
	s.mux.HandleFunc("POST /api/batches/{id}/start", s.startBatch)
	s.mux.HandleFunc("POST /api/batches/{id}/pause", s.pauseBatch)
	s.mux.HandleFunc("POST /api/batches/{id}/resume", s.resumeBatch)
	s.mux.HandleFunc("POST /api/batches/{id}/rollback", s.rollbackBatch)
	s.mux.HandleFunc("POST /api/batches/{id}/verify", s.verifyBatch)

	s.mux.HandleFunc("GET /api/gaps", s.getGaps)
	s.mux.HandleFunc("POST /api/gaps/simulate", s.simulateGaps)
	s.mux.HandleFunc("GET /api/gaps/simulate", s.simulateGaps)
	s.mux.HandleFunc("POST /api/probe", s.probeCapabilities)
	s.mux.HandleFunc("GET /api/probe", s.probeCapabilities)
	s.mux.HandleFunc("GET /api/route", s.resolveRoute)
	s.mux.HandleFunc("POST /api/route", s.resolveRoute)

	s.mux.HandleFunc("GET /api/snapshots", s.listSnapshots)
	s.mux.HandleFunc("GET /api/snapshots/{id}", s.getSnapshot)
	s.mux.HandleFunc("GET /mock/probe", probe.MockHandler(s.service.ModelForProbe))
	s.mux.HandleFunc("POST /mock/probe", probe.MockHandler(s.service.ModelForProbe))
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, recovered)
			writeError(w, http.StatusInternalServerError, "internal server error")
		}
	}()
	s.mux.ServeHTTP(w, r)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	data, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func (s *Server) getState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.service.State())
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message, "status": status})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, value any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("请求体不能为空")
		}
		return fmt.Errorf("JSON 请求体无效: %w", err)
	}
	var extra any
	if decoder.Decode(&extra) == nil {
		return fmt.Errorf("请求体只能包含一个 JSON 对象")
	}
	return nil
}

func splitCapabilities(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.Split(value, ",")
}
