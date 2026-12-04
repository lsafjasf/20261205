// Package server exposes the hallucination evaluation report through an HTML
// page and JSON endpoints using only the Go standard library.
package server

import (
	"encoding/json"
	"html/template"
	"net/http"
	"strconv"

	"hallucination-eval/internal/domain"
)

// Server serves a persisted evaluation report.
type Server struct {
	report   *domain.Report
	template *template.Template
}

// New parses the embedded page template alongside the report.
func New(report *domain.Report) (*Server, error) {
	tmpl, err := template.New("report").Funcs(template.FuncMap{
		"pct": func(rate float64) string {
			return strconv.FormatFloat(rate*100, 'f', 0, 64) + "%"
		},
	}).Parse(pageTemplate)
	if err != nil {
		return nil, err
	}
	return &Server{report: report, template: tmpl}, nil
}

// Handler registers all routes on a fresh mux.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handlePage)
	mux.HandleFunc("/api/report", s.handleReport)
	mux.HandleFunc("/api/judgments", s.handleJudgments)
	mux.HandleFunc("/healthz", s.handleHealth)
	return mux
}

func (s *Server) handlePage(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/" {
		http.NotFound(writer, request)
		return
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.template.Execute(writer, s.report); err != nil {
		http.Error(writer, "页面渲染失败: "+err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleReport(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, s.report)
}

func (s *Server) handleJudgments(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, s.report.Judgments)
}

func (s *Server) handleHealth(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, map[string]string{"status": "ok"})
}

func writeJSON(writer http.ResponseWriter, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(payload); err != nil {
		http.Error(writer, "JSON 编码失败: "+err.Error(), http.StatusInternalServerError)
	}
}
