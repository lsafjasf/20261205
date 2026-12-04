package usage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Server struct {
	store    *Store
	tenantID string
	assets   fs.FS
	now      func() time.Time
	mux      *http.ServeMux
}

func NewServer(store *Store, tenantID string, assets fs.FS) *Server {
	server := &Server{
		store:    store,
		tenantID: tenantID,
		assets:   assets,
		now:      time.Now,
	}
	server.routes()
	return server
}

func (s *Server) SetClock(now func() time.Time) {
	s.now = now
}

func (s *Server) Handler() http.Handler {
	return securityHeaders(s.mux)
}

func (s *Server) routes() {
	s.mux = http.NewServeMux()
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/dashboard", s.handleDashboard)
	s.mux.HandleFunc("GET /api/exports/{id}", s.handleExportDetail)
	s.mux.HandleFunc("GET /api/exports/{id}/download/{format}", s.handleDownload)
	s.mux.HandleFunc("POST /api/exports", s.handleCreateExport)
	s.mux.HandleFunc("POST /api/demo/late-arrival", s.handleDemoLateArrival)
	if s.assets != nil {
		staticFS, err := fs.Sub(s.assets, "static")
		if err == nil {
			s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
		}
		s.mux.HandleFunc("GET /{$}", s.handleIndex)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(s.assets, "index.html")
	if err != nil {
		http.Error(w, "页面资源不可用", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"tenant":  s.tenantID,
		"service": "customer-usage-export",
	})
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	snapshot := s.store.Snapshot(s.tenantID)
	at := s.now().UTC()
	period, err := s.periodFromRequest(r, snapshot, at)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	filters := Filters{
		Function: r.URL.Query().Get("function"),
		Model:    r.URL.Query().Get("model"),
	}
	dashboard, err := BuildDashboard(snapshot, period, filters, at)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dashboard)
}

func (s *Server) periodFromRequest(r *http.Request, snapshot DataSnapshot, at time.Time) (Period, error) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" && to == "" {
		return DefaultPeriod(snapshot, at)
	}
	if from == "" || to == "" {
		return Period{}, fmt.Errorf("%w: from 与 to 必须同时提供", ErrInvalidPeriod)
	}
	timezone := r.URL.Query().Get("timezone")
	if timezone == "" {
		caliber, err := selectCaliber(snapshot.Calibers, at)
		if err != nil {
			return Period{}, err
		}
		timezone = caliber.Timezone
	}
	return ParsePeriod(from, to, timezone)
}

type createExportRequest struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Function string `json:"function"`
	Model    string `json:"model"`
	Kind     string `json:"kind"`
}

func (s *Server) handleCreateExport(w http.ResponseWriter, r *http.Request) {
	var input createExportRequest
	if err := decodeJSON(r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "请求体不是有效 JSON")
		return
	}
	snapshot := s.store.Snapshot(s.tenantID)
	at := s.now().UTC()
	period, err := s.periodFromValues(input.From, input.To, snapshot, at)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	filters := NormalizeFilters(Filters{Function: input.Function, Model: input.Model})
	record, err := s.store.CreateExport(ExportRequest{
		TenantID: s.tenantID,
		Period:   period,
		Filters:  filters,
		Kind:     input.Kind,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidPeriod), errors.Is(err, ErrNoCaliber):
			writeAPIError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrNoSupplementData), errors.Is(err, ErrNoBaseExport):
			writeAPIError(w, http.StatusConflict, err.Error())
		default:
			writeAPIError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (s *Server) periodFromValues(from, to string, snapshot DataSnapshot, at time.Time) (Period, error) {
	if from == "" && to == "" {
		return DefaultPeriod(snapshot, at)
	}
	if from == "" || to == "" {
		return Period{}, fmt.Errorf("%w: from 与 to 必须同时提供", ErrInvalidPeriod)
	}
	caliber, err := selectCaliber(snapshot.Calibers, at)
	if err != nil {
		return Period{}, err
	}
	return ParsePeriod(from, to, caliber.Timezone)
}

func (s *Server) handleExportDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	data, _, err := s.store.ExportFile(s.tenantID, id, "json")
	if err != nil {
		if errors.Is(err, ErrExportNotFound) {
			writeAPIError(w, http.StatusNotFound, "导出不存在")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	format := strings.ToLower(r.PathValue("format"))
	if format != "json" && format != "csv" {
		writeAPIError(w, http.StatusBadRequest, "仅支持 json 或 csv 下载")
		return
	}
	data, filename, err := s.store.ExportFile(s.tenantID, id, format)
	if err != nil {
		if errors.Is(err, ErrExportNotFound) {
			writeAPIError(w, http.StatusNotFound, "导出不存在")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	contentType := "application/octet-stream"
	if format == "json" {
		contentType = "application/json; charset=utf-8"
	} else {
		contentType = "text/csv; charset=utf-8"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

type demoLateRequest struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Function string `json:"function"`
	Model    string `json:"model"`
}

func (s *Server) handleDemoLateArrival(w http.ResponseWriter, r *http.Request) {
	var input demoLateRequest
	if r.Body != nil {
		_ = decodeJSON(r, &input)
	}
	snapshot := s.store.Snapshot(s.tenantID)
	at := s.now().UTC()
	period, err := s.periodFromValues(input.From, input.To, snapshot, at)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	loc, err := time.LoadLocation(period.Timezone)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	start, end, err := period.bounds()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	occurredAt := at.In(loc).Add(-90 * time.Minute)
	if occurredAt.Before(start) {
		occurredAt = start.Add(9 * time.Hour)
	}
	if !occurredAt.Before(end) {
		occurredAt = end.Add(-2 * time.Hour)
	}
	function := strings.TrimSpace(input.Function)
	if function == "" || function == "all" {
		function = "chat"
	}
	model := strings.TrimSpace(input.Model)
	if model == "" || model == "all" {
		model = "gpt-4.1-mini"
	}
	event := Event{
		ID:             "evt_late_demo_" + randomHex(4),
		TenantID:       s.tenantID,
		OccurredAt:     occurredAt.Truncate(time.Minute),
		ReceivedAt:     at,
		Function:       function,
		Model:          model,
		Calls:          17,
		InputTokens:    12600,
		OutputTokens:   3100,
		CachedTokens:   4200,
		ToolCalls:      6,
		ToolCostMicros: 45000,
		Late:           true,
	}
	stored, err := s.store.AddLateEvent(event)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	after := s.store.Snapshot(s.tenantID)
	pendingFilters := NormalizeFilters(Filters{Function: input.Function, Model: input.Model})
	pending := PendingLateEvents(after, period, pendingFilters, at)
	writeJSON(w, http.StatusCreated, map[string]any{
		"event":   stored,
		"pending": len(pending),
		"period":  period,
	})
}

func decodeJSON(r *http.Request, target any) error {
	if r.Body == nil {
		return io.EOF
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "响应序列化失败")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func randomHex(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
