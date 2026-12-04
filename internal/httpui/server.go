package httpui

import (
	"encoding/json"
	"net/http"
	"sloagent/internal/slo"
)

type Server struct {
	collector  *slo.Collector
	thresholds []slo.Threshold
	protection slo.Protection
}

func NewServer(c *slo.Collector, thresholds []slo.Threshold, protection slo.Protection) *Server {
	return &Server{collector: c, thresholds: thresholds, protection: protection}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handlePage)
	mux.HandleFunc("/api/thresholds", s.handleThresholds)
	mux.HandleFunc("/api/protection", s.handleProtection)
	mux.HandleFunc("/api/windows", s.handleWindows)
	mux.HandleFunc("/api/records", s.handleRecords)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(value)
}

func (s *Server) handleThresholds(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.thresholds)
}

func (s *Server) handleProtection(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.protection)
}
