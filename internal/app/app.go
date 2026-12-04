package app

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"attachment-shield/internal/model"
	"attachment-shield/internal/scanner"
	"attachment-shield/internal/store"
	"attachment-shield/webui"
)

type App struct {
	store    *store.Store
	scanner  *scanner.Scanner
	renderer *webui.Renderer
}

type indexData struct {
	Title           string
	Records         []model.AttachmentRecord
	ContextRecords  []model.AttachmentRecord
	Total           int
	Safe            int
	Blocked         int
	ReviewRequested int
	DataPath        string
}

type reviewData struct {
	Title               string
	Record              model.AttachmentRecord
	DataPath            string
	ReviewJustRequested bool
}

func New(scanStore *store.Store, attachmentScanner *scanner.Scanner, renderer *webui.Renderer) *App {
	return &App{store: scanStore, scanner: attachmentScanner, renderer: renderer}
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", webui.StaticHandler())
	mux.HandleFunc("GET /", a.dashboard)
	mux.HandleFunc("GET /attachments/{id}", a.reviewPage)
	mux.HandleFunc("POST /attachments/{id}/review", a.requestReviewForm)
	mux.HandleFunc("POST /api/attachments", a.uploadAttachment)
	mux.HandleFunc("GET /api/attachments", a.attachmentsJSON)
	mux.HandleFunc("GET /api/attachments/{id}", a.attachmentJSON)
	mux.HandleFunc("POST /api/attachments/{id}/review", a.requestReviewJSON)
	mux.HandleFunc("GET /api/records", a.recordsJSON)
	mux.HandleFunc("GET /api/context", a.contextJSON)
	mux.HandleFunc("GET /healthz", a.health)
	return securityHeaders(mux)
}

func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	records := a.store.List()
	contextRecords := make([]model.AttachmentRecord, 0, len(records))
	data := indexData{
		Title:    "隔离附件控制台",
		Records:  records,
		Total:    len(records),
		DataPath: a.store.DataPath(),
	}
	for _, record := range records {
		if record.ContextEligible && record.Conclusion == model.ConclusionSafe {
			data.Safe++
			contextRecords = append(contextRecords, record)
		}
		if record.IsBlocked() {
			data.Blocked++
		}
		if record.Review.Status == model.ReviewRequested {
			data.ReviewRequested++
		}
	}
	data.ContextRecords = contextRecords
	if err := a.renderer.RenderIndex(w, http.StatusOK, data); err != nil {
		log.Printf("render dashboard: %v", err)
	}
}

func (a *App) reviewPage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	record, ok := a.store.Get(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	data := reviewData{
		Title:               record.OriginalName + " · 扫描复核",
		Record:              record,
		DataPath:            a.store.DataPath(),
		ReviewJustRequested: r.URL.Query().Get("review") == "requested",
	}
	if err := a.renderer.RenderReview(w, http.StatusOK, data); err != nil {
		log.Printf("render review page: %v", err)
	}
}

func (a *App) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"record_file": a.store.DataPath(),
	})
}

func (a *App) contextJSON(w http.ResponseWriter, _ *http.Request) {
	records := a.store.List()
	contextRecords := make([]model.AttachmentRecord, 0, len(records))
	excluded := 0
	for _, record := range records {
		if record.ContextEligible && record.Conclusion == model.ConclusionSafe {
			contextRecords = append(contextRecords, record)
		} else {
			excluded++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"policy":         "only safe attachments with context_eligible=true may enter model context",
		"attachments":    contextRecords,
		"excluded_count": excluded,
	})
}

func (a *App) recordsJSON(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.store.Snapshot())
}

func (a *App) attachmentsJSON(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.store.Snapshot())
}

func (a *App) attachmentJSON(w http.ResponseWriter, r *http.Request) {
	record, ok := a.store.Get(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment record not found"})
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		if r.URL.Path == "/" || strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/attachments/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
