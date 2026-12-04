// Package api exposes the forecast result page and read-only JSON endpoints.
// The HTML page is rendered on every request from data/result.json (the
// forecast result), so the usage page is always provided by the result rather
// than by hard-coded markup.
package api

import (
	"encoding/json"
	"net/http"

	"usageforecast/internal/report"
	"usageforecast/internal/store"
)

// Server holds the data/config directories.
type Server struct {
	DataDir   string
	ConfigDir string
}

// NewServer builds the routed handler.
func NewServer(dataDir, configDir string) http.Handler {
	s := &Server{DataDir: dataDir, ConfigDir: configDir}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handlePage)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/result", s.handleResult)
	mux.HandleFunc("GET /api/sensitivity", s.handleSensitivity)
	mux.HandleFunc("GET /api/versions", s.handleVersions)
	mux.HandleFunc("GET /api/deviations", s.handleDeviations)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	res, err := store.LoadResult(s.DataDir)
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><body style="font-family:sans-serif;padding:40px">
<h2>预测结果尚未生成</h2><p>请先运行 <code>go run . run</code>（或依次执行 mock → forecast → backfill → forecast）。</p></body>`))
		return
	}
	priceLog, _ := store.LoadPriceVersions(s.DataDir)
	trafficLog, _ := store.LoadTrafficLog(s.DataDir)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := report.Render(w, res, priceLog, trafficLog); err != nil {
		http.Error(w, "页面渲染失败: "+err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleResult(w http.ResponseWriter, r *http.Request) {
	res, err := store.LoadResult(s.DataDir)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "result not found: run forecast first")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSensitivity(w http.ResponseWriter, r *http.Request) {
	res, err := store.LoadResult(s.DataDir)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "result not found")
		return
	}
	writeJSON(w, http.StatusOK, res.Sensitivity)
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	priceLog, err := store.LoadPriceVersions(s.DataDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	trafficLog, err := store.LoadTrafficLog(s.DataDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"price_versions":      priceLog.Versions,
		"traffic_adjustments": trafficLog.Adjustments,
	})
}

func (s *Server) handleDeviations(w http.ResponseWriter, r *http.Request) {
	log, err := store.LoadDeviationLog(s.DataDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	corrections, err := store.LoadCorrections(s.DataDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deviation_log": log,
		"corrections":   corrections,
	})
}
