// Package api 提供透明面板的 HTTP 服务与 JSON API，并内嵌单文件前端页面。
// 仅使用 Go 1.24 标准库（net/http、encoding/json、embed）。
package api

import (
	"embed"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"modelpanel/internal/service"
)

//go:embed web/index.html
var indexHTML []byte

// WebFS 保留 embed.FS 引用，便于将来扩展静态资源。
//
//go:embed web
var webFS embed.FS

// Server 持有应用服务与 HTTP 路由。
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

// New 创建 API 服务器并注册路由。
func New(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler 返回带日志中间件的 HTTP Handler（测试与 ListenAndServe 共用）。
func (s *Server) Handler() http.Handler {
	return s.logMiddleware(s.mux)
}

// ListenAndServe 启动 HTTP 服务。
func (s *Server) ListenAndServe(addr string) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("模型选择透明面板已启动：http://%s/ （配置 %s）", addr, s.svc.Config().Version)
	return srv.ListenAndServe()
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /", s.handleIndex)
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/meta", s.handleMeta)
	s.mux.HandleFunc("GET /api/config", s.handleGetConfig)
	s.mux.HandleFunc("PUT /api/config", s.handleUpdateConfig)
	s.mux.HandleFunc("POST /api/config/reload", s.handleReloadConfig)
	s.mux.HandleFunc("POST /api/config/preset", s.handlePreset)
	s.mux.HandleFunc("GET /api/models", s.handleModels)
	s.mux.HandleFunc("POST /api/route", s.handleRoute)
	s.mux.HandleFunc("GET /api/records", s.handleRecords)
	s.mux.HandleFunc("GET /api/records/{id}", s.handleRecordOne)
	s.mux.HandleFunc("GET /api/config-versions", s.handleConfigVersions)
	s.mux.HandleFunc("GET /api/budget", s.handleBudget)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(indexHTML)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"time":            time.Now().Format(time.RFC3339),
		"config_version":  s.svc.Config().Version,
		"config_checksum": s.svc.ConfigChecksum(),
	})
}

// statusRecorder 捕获响应状态码用于访问日志。
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path != "/" {
			log.Printf("%s %s -> %d (%dms)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Milliseconds())
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg, "status": status})
}
