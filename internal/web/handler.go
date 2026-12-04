// Package web 使用 net/http 与 html/template（Go 标准库）渲染事件页，
// 页面数据全部来自 pipeline 基于 JSON 存储构建的视图。
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"sort"
	"strings"

	"secfeed/internal/anomaly"
	"secfeed/internal/model"
	"secfeed/internal/pipeline"
	"secfeed/internal/storage"
)

//go:embed templates/*.html
var templateFS embed.FS

// Handler 持有 HTTP 路由与依赖。
type Handler struct {
	pipe *pipeline.Pipeline
	tmpl *template.Template
}

type indexRow struct {
	CorrelationID string
	EventCount    int
}

type reusedTokenRow struct {
	Token string
	Count int
}

// EvidenceView 是攻击证据的对外表示，在存储模型之外补充运行期校验结果。
type EvidenceView struct {
	model.Evidence
	Verified bool `json:"verified"`
}

func toEvidenceViews(in []model.Evidence) []EvidenceView {
	out := make([]EvidenceView, 0, len(in))
	for _, evd := range in {
		out = append(out, EvidenceView{Evidence: evd, Verified: evd.Verified})
	}
	return out
}

type incidentPageData struct {
	View            pipeline.EventView
	ReusedTokenRows []reusedTokenRow
	ViewJSON        string
}

// apiView 是事件页视图的对外 JSON 表示，证据补充运行期校验字段。
type apiView struct {
	CorrelationID string                `json:"correlation_id"`
	Events        []model.Event         `json:"events"`
	Versions      []model.VersionRecord `json:"versions"`
	Evidence      []EvidenceView        `json:"evidence"`
	Anomalies     []anomaly.Match       `json:"anomalies"`
	ReusedTokens  map[string]int        `json:"reused_tokens"`
}

func toAPIView(v pipeline.EventView) apiView {
	return apiView{
		CorrelationID: v.CorrelationID,
		Events:        v.Events,
		Versions:      v.Versions,
		Evidence:      toEvidenceViews(v.Evidence),
		Anomalies:     v.Anomalies,
		ReusedTokens:  v.ReusedTokens,
	}
}

// New 创建 Handler 并解析嵌入模板。
func New(pipe *pipeline.Pipeline) (*Handler, error) {
	tmpl, err := template.New("").Funcs(template.FuncMap{
		"jsonIndent": func(v any) (string, error) {
			raw, err := json.MarshalIndent(v, "", "  ")
			if err != nil {
				return "", err
			}
			return string(raw), nil
		},
	}).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Handler{pipe: pipe, tmpl: tmpl}, nil
}

// Router 注册全部路由（Go 1.22+ 方法与通配符语法，go.mod 声明 1.24）。
func (h *Handler) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.handleIndex)
	mux.HandleFunc("GET /incidents/{id}", h.handleIncident)
	mux.HandleFunc("GET /api/incidents", h.handleListAPI)
	mux.HandleFunc("GET /api/incidents/{id}", h.handleIncidentAPI)
	mux.HandleFunc("POST /api/events", h.handleIngest)
	mux.HandleFunc("POST /api/backfill", h.handleBackfill)
	mux.HandleFunc("POST /api/revoke", h.handleRevoke)
	mux.HandleFunc("POST /api/evidence", h.handleEvidence)
	mux.HandleFunc("GET /api/mask-stats", h.handleMaskStats)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux
}

func (h *Handler) handleIndex(w http.ResponseWriter, _ *http.Request) {
	counts := map[string]int{}
	for _, id := range h.pipe.ListCorrelations() {
		view, err := h.pipe.ViewCorrelation(id)
		if err == nil {
			counts[id] = len(view.Events)
		}
	}
	rows := make([]indexRow, 0, len(counts))
	for id, n := range counts {
		rows = append(rows, indexRow{CorrelationID: id, EventCount: n})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].CorrelationID < rows[j].CorrelationID })
	h.render(w, "index.html", map[string]any{"Items": rows})
}

func (h *Handler) handleIncident(w http.ResponseWriter, r *http.Request) {
	view, ok := h.loadView(w, r)
	if !ok {
		return
	}
	h.renderIncident(w, view)
}

func (h *Handler) handleIncidentAPI(w http.ResponseWriter, r *http.Request) {
	view, ok := h.loadView(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, toAPIView(view))
}

func (h *Handler) handleListAPI(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"correlation_ids": h.pipe.ListCorrelations()})
}

func (h *Handler) handleIngest(w http.ResponseWriter, r *http.Request) {
	var req pipeline.IngestRequest
	if !decode(w, r, &req) {
		return
	}
	ev, err := h.pipe.Ingest(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

func (h *Handler) handleBackfill(w http.ResponseWriter, r *http.Request) {
	var req pipeline.BackfillRequest
	if !decode(w, r, &req) {
		return
	}
	ev, rec, err := h.pipe.Backfill(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"event": ev, "version": rec})
}

func (h *Handler) handleRevoke(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventID  string `json:"event_id"`
		Operator string `json:"operator"`
		Reason   string `json:"reason"`
	}
	if !decode(w, r, &req) {
		return
	}
	ev, rec, err := h.pipe.Revoke(req.EventID, req.Operator, req.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"event": ev, "version": rec})
}

func (h *Handler) handleEvidence(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventID     string `json:"event_id"`
		ConfirmedBy string `json:"confirmed_by"`
		Reason      string `json:"reason"`
	}
	if !decode(w, r, &req) {
		return
	}
	evidence, err := h.pipe.ConfirmEvidence(req.EventID, req.ConfirmedBy, req.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, evidence)
}

func (h *Handler) handleMaskStats(w http.ResponseWriter, _ *http.Request) {
	stats := h.pipe.MaskerStats()
	writeJSON(w, http.StatusOK, map[string]any{
		"total_hits":    stats.TotalHits,
		"unique_tokens": stats.UniqueTokens,
		"reuse":         stats.Reuse,
	})
}

func (h *Handler) loadView(w http.ResponseWriter, r *http.Request) (pipeline.EventView, bool) {
	view, err := h.pipe.ViewCorrelation(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return pipeline.EventView{}, false
	}
	return view, true
}

func (h *Handler) renderIncident(w http.ResponseWriter, view pipeline.EventView) {
	rows := make([]reusedTokenRow, 0, len(view.ReusedTokens))
	for token, count := range view.ReusedTokens {
		rows = append(rows, reusedTokenRow{Token: token, Count: count})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Token < rows[j].Token })

	h.render(w, "incident.html", incidentPageData{
		View:            view,
		ReusedTokenRows: rows,
		ViewJSON:        string(mustMarshalIndent(toAPIView(view))),
	})
}

func (h *Handler) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "模板渲染失败: "+err.Error(), http.StatusInternalServerError)
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体不是合法 JSON: " + err.Error()})
		return false
	}
	return true
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, storage.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, storage.ErrEvidenceImmutable):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// RenderIncidentForSnapshot 供快照导出复用，避免在 cmd 中重复拼装页面数据。
func (h *Handler) RenderIncidentForSnapshot(view pipeline.EventView) ([]byte, error) {
	rows := make([]reusedTokenRow, 0, len(view.ReusedTokens))
	for token, count := range view.ReusedTokens {
		rows = append(rows, reusedTokenRow{Token: token, Count: count})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Token < rows[j].Token })
	raw := mustMarshalIndent(toAPIView(view))

	var buf strings.Builder
	if err := h.tmpl.ExecuteTemplate(&buf, "incident.html", incidentPageData{
		View:            view,
		ReusedTokenRows: rows,
		ViewJSON:        string(raw),
	}); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}

func mustMarshalIndent(v any) []byte {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return []byte("{}")
	}
	return raw
}
