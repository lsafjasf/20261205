package web

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"citeguard/internal/domain"
	"citeguard/internal/eval"
)

// Server 持有评测报告与产物目录，提供评测页和只读 JSON 接口。
type Server struct {
	rep    *domain.Report
	artDir string
	mux    *http.ServeMux
}

// NewServer 创建 HTTP 服务器。
func NewServer(rep *domain.Report, artDir string) *Server {
	s := &Server{rep: rep, artDir: artDir, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler 返回带访问日志的处理器。
func (s *Server) Handler() http.Handler { return logRequests(s.mux) }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/report", s.handleReport)
	s.mux.HandleFunc("GET /api/evidence-support", s.handleSupport)
	s.mux.HandleFunc("GET /api/quarantine", s.handleQuarantine)
	s.mux.HandleFunc("GET /api/manifest", s.handleManifest)
	s.mux.HandleFunc("GET /api/trace", s.handleTrace)
	s.mux.HandleFunc("GET /", s.handlePage)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "run_id": s.rep.RunID, "pipeline_pass": s.rep.Summary.PipelinePass,
		"time": time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleReport(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.rep)
}

func (s *Server) handleSupport(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, domain.SupportFile{
		RunID: s.rep.RunID, UpdatedAt: s.rep.GeneratedAt, Records: s.rep.Support,
	})
}

func (s *Server) handleQuarantine(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, domain.QuarantineFile{
		RunID: s.rep.RunID, UpdatedAt: s.rep.GeneratedAt, Records: s.rep.Quarantine,
	})
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	data, err := os.ReadFile(filepath.Join(s.artDir, eval.ManifestFileName))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "manifest 尚未生成"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *Server) handleTrace(w http.ResponseWriter, _ *http.Request) {
	events, err := eval.ReadTrace(s.artDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run_id": s.rep.RunID, "events": events})
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	pagePath := filepath.Join(s.artDir, eval.PageFileName)
	if _, err := os.Stat(pagePath); err == nil {
		http.ServeFile(w, r, pagePath)
		return
	}
	var manifest *domain.Manifest
	if data, err := os.ReadFile(filepath.Join(s.artDir, eval.ManifestFileName)); err == nil {
		_ = json.Unmarshal(data, &manifest)
	}
	htmlBytes, err := RenderPage(s.rep, manifest)
	if err != nil {
		http.Error(w, "page render failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(htmlBytes)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(sw, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), sw.status, time.Since(start).Round(time.Millisecond))
	})
}
