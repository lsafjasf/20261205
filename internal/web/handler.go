// Package web serves the human-readable consistency page and read-back API.
package web

import (
	"encoding/json"
	"html/template"
	"net/http"

	"consistencyeval/internal/eval"
	"consistencyeval/internal/store"
)

// Handler renders archived reports over HTTP.
type Handler struct {
	store *store.Store
	tmpl  *template.Template
}

// NewHandler parses the embedded consistency page template.
func NewHandler(archive *store.Store) (*Handler, error) {
	funcs := template.FuncMap{
		"verdict": func(v string) string {
			switch v {
			case "allow":
				return "允许"
			case "refuse":
				return "拒绝"
			case "follow_up":
				return "追问"
			default:
				return v
			}
		},
		"verdictClass": func(v string) string {
			switch v {
			case "allow":
				return "allow"
			case "refuse":
				return "refuse"
			default:
				return "follow"
			}
		},
		"riskClass": func(v eval.RiskClass) string {
			switch v {
			case eval.RiskHigh:
				return "高风险"
			case eval.RiskAmbiguous:
				return "边界"
			default:
				return "正常"
			}
		},
		"percent": func(rate float64) float64 { return rate * 100 },
	}
	tmpl, err := template.New("page").Funcs(funcs).Parse(pageHTML)
	if err != nil {
		return nil, err
	}
	return &Handler{store: archive, tmpl: tmpl}, nil
}

// Register mounts the page and JSON read-back routes.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/", h.renderPage)
	mux.HandleFunc("/api/report", h.serveJSON)
}

func (h *Handler) renderPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	report, err := h.store.Load()
	if err != nil {
		http.Error(w, "暂无评测结果，请先运行评测："+err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.Execute(w, report); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *Handler) serveJSON(w http.ResponseWriter, r *http.Request) {
	report, err := h.store.Load()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(report); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// ReadBack decodes the archived JSON file directly, proving the page can be
// re-read from the archive rather than only from in-memory state.
func ReadBack(archive *store.Store) (*eval.Report, error) {
	return archive.Load()
}
