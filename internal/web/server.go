// Package web 提供模型端点健康页及其可核对的 JSON 查询接口。
// 页面为内嵌的单文件前端，曲线数据来自 curve.Store（recovery_curve.json），
// 路由数据来自 routing.Store（routing.json）。
package web

import (
	"context"
	_ "embed"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"healthpage/internal/curve"
	"healthpage/internal/mockup"
	"healthpage/internal/monitor"
	"healthpage/internal/probe"
	"healthpage/internal/routing"
)

//go:embed index.html
var indexHTML []byte

// Config 是 Web 服务依赖。
type Config struct {
	Addr       string
	Monitor    *monitor.Monitor
	Curve      *curve.Store
	Routing    *routing.Store
	Controller *routing.Controller
	Router     *routing.Router
	Mock       *mockup.Server
	DataDir    string
}

// Server 健康页 HTTP 服务。
type Server struct {
	cfg Config
	mux *http.ServeMux
	srv *http.Server
}

// New 创建 Web 服务并注册路由。
func New(cfg Config) *Server {
	mux := http.NewServeMux()
	s := &Server{
		cfg: cfg,
		mux: mux,
		srv: &http.Server{
			Addr:              cfg.Addr,
			Handler:           logging(mux),
			ReadHeaderTimeout: 10 * time.Second,
		},
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /", s.handleIndex)
	m.HandleFunc("GET /api/healthz", s.handleHealthz)
	m.HandleFunc("GET /api/overview", s.handleOverview)
	m.HandleFunc("GET /api/metrics", s.handleMetrics)
	m.HandleFunc("GET /api/samples", s.handleSamples)
	m.HandleFunc("GET /api/audit", s.handleAudit)
	m.HandleFunc("GET /api/recovery-curve", s.handleCurve)
	m.HandleFunc("GET /api/routing", s.handleRoutingGet)
	m.HandleFunc("POST /api/routing", s.handleRoutingUpdate)
	m.HandleFunc("POST /api/routing/resume-auto", s.handleRoutingResume)
	m.HandleFunc("GET /api/routing/decisions", s.handleRoutingDecisions)
	m.HandleFunc("POST /api/evaluate", s.handleEvaluate)
	m.HandleFunc("GET /api/mock/state", s.handleMockState)
	m.HandleFunc("POST /api/mock/scenario", s.handleMockScenario)
	m.HandleFunc("POST /v1/chat/completions", s.cfg.Router.ServeHTTP)
}

// HTTPServer 暴露底层 server 供 app 用预建监听器启动。
func (s *Server) HTTPServer() *http.Server { return s.srv }

// Shutdown 优雅关闭。
func (s *Server) Shutdown(ctx context.Context) error { return s.srv.Shutdown(ctx) }

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(indexHTML)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "time": time.Now().UTC()})
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	snap := s.cfg.Monitor.Snapshot()
	routeCfg := s.cfg.Routing.Get()
	curveDoc := s.cfg.Curve.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": time.Now().UTC(),
		"status":       snap.Status,
		"health":       snap.Health,
		"snapshot":     snap,
		"ramp":         routeCfg.Ramp,
		"endpoints":    routeCfg.Endpoints,
		"stages":       routeCfg.Stages,
		"curve_summary": map[string]any{
			"points": len(curveDoc.Points),
			"events": len(curveDoc.Events),
			"path":   s.cfg.Curve.Path(),
		},
		"files": map[string]string{
			"recovery_curve": s.cfg.Curve.Path(),
			"routing":        s.cfg.Routing.Path(),
			"data_dir":       s.cfg.DataDir,
		},
	})
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	window, label := parseWindow(r.URL.Query().Get("window"))
	metrics := s.cfg.Monitor.MetricsFor(window, label)
	writeJSON(w, http.StatusOK, map[string]any{
		"query":   r.URL.Query().Get("window"),
		"window":  label,
		"metrics": metrics,
	})
}

func (s *Server) handleSamples(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 500 {
		limit = 500
	}
	var kind probe.Kind
	if k := probe.Kind(r.URL.Query().Get("kind")); k != "" {
		kind = k
	}
	window, _ := parseWindow(r.URL.Query().Get("window"))
	samples := s.cfg.Monitor.QuerySamples(limit, kind, window)
	writeJSON(w, http.StatusOK, map[string]any{"limit": limit, "kind": string(kind), "samples": samples})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	counts := s.cfg.Monitor.KindCounts()
	curveDoc := s.cfg.Curve.Snapshot()
	routeCfg := s.cfg.Routing.Get()
	total := 0
	for _, n := range counts {
		total += n
	}
	all := s.cfg.Monitor.MetricsFor(0, "all")
	checks := []map[string]any{
		{"name": "样本总数一致", "ok": total == all.Samples, "ring_total": total, "metrics_total": all.Samples},
		{"name": "曲线文件点数", "ok": len(curveDoc.Points) > 0 || len(curveDoc.Events) == 0, "points": len(curveDoc.Points), "events": len(curveDoc.Events), "file": s.cfg.Curve.Path()},
		{"name": "路由比例合法", "ok": routeCfg.Ramp.TrafficPercent >= 0 && routeCfg.Ramp.TrafficPercent <= 100, "traffic_percent": routeCfg.Ramp.TrafficPercent, "file": s.cfg.Routing.Path()},
		{"name": "限流样例可核对", "ok": counts[probe.KindRateLimited] > 0, "count": counts[probe.KindRateLimited]},
		{"name": "结构错误样例可核对", "ok": counts[probe.KindStructural] > 0, "count": counts[probe.KindStructural]},
	}
	allOK := true
	for _, c := range checks {
		if ok, _ := c["ok"].(bool); !ok {
			allOK = false
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": time.Now().UTC(),
		"all_ok":       allOK,
		"kind_counts":  counts,
		"checks":       checks,
		"curve_file":   s.cfg.Curve.Path(),
		"routing_file": s.cfg.Routing.Path(),
	})
}

func (s *Server) handleCurve(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.cfg.Curve.Snapshot())
}

func (s *Server) handleRoutingGet(w http.ResponseWriter, r *http.Request) {
	if _, err := s.cfg.Routing.ReloadIfChanged(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Routing.Get())
}

type routingUpdateRequest struct {
	TrafficPercent *int   `json:"traffic_percent"`
	Reason         string `json:"reason"`
}

func (s *Server) handleRoutingUpdate(w http.ResponseWriter, r *http.Request) {
	var req routingUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求体必须是 JSON: " + err.Error()})
		return
	}
	if req.TrafficPercent == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 traffic_percent 字段（0-100）"})
		return
	}
	reason := req.Reason
	if reason == "" {
		reason = "健康页手动设置新请求流量比例"
	}
	cfg, err := s.cfg.Controller.SetManualPercent(*req.TrafficPercent, reason)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleRoutingResume(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.cfg.Controller.ResumeAuto()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleRoutingDecisions(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"decisions": s.cfg.Router.Decisions(limit)})
}

func (s *Server) handleEvaluate(w http.ResponseWriter, r *http.Request) {
	sample := s.cfg.Monitor.EvaluateNow(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"sample": sample, "snapshot": s.cfg.Monitor.Snapshot()})
}

func (s *Server) handleMockState(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Mock == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "未配置本地 mock"})
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Mock.State())
}

type scenarioRequest struct {
	Phase string `json:"phase"`
}

func (s *Server) handleMockScenario(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Mock == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "未配置本地 mock"})
		return
	}
	var req scenarioRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求体必须是 JSON: " + err.Error()})
		return
	}
	phase := normalizeScenario(req.Phase)
	if phase == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "phase 必须是 auto|baseline|outage|recovered|healthy"})
		return
	}
	s.cfg.Mock.SetOverride(mockup.Phase(phase))
	log.Printf("mock 场景切换为 %s", phase)
	writeJSON(w, http.StatusOK, s.cfg.Mock.State())
}

func normalizeScenario(p string) string {
	switch p {
	case "", "auto":
		return string(mockup.PhaseAuto)
	case "baseline":
		return string(mockup.PhaseBaseline)
	case "outage", "fault":
		return string(mockup.PhaseOutage)
	case "recovered", "healthy":
		return string(mockup.PhaseRecovered)
	default:
		return ""
	}
}

func parseWindow(raw string) (time.Duration, string) {
	if raw == "" {
		return 30 * time.Second, "30s"
	}
	if raw == "all" {
		return 0, "all"
	}
	if d, err := time.ParseDuration(raw); err == nil {
		return d, raw
	}
	if n, err := strconv.Atoi(raw); err == nil {
		return time.Duration(n) * time.Second, raw + "s"
	}
	return 30 * time.Second, "30s"
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// statusRecorder 记录响应状态码用于访问日志。
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
	})
}
