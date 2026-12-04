// Package web serves the read-only AI 配置漂移页 and its JSON APIs using
// only net/http + html/template + go:embed from the Go 1.24 standard
// library. The page never mutates configuration.
package web

import (
	"embed"
	"encoding/json"
	"html/template"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/lsafjasf/driftguard/internal/drift"
	"github.com/lsafjasf/driftguard/internal/mock"
	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/service"
)

//go:embed page.html
var pageFS embed.FS

// DriftRow is a drift plus its current remediation status for the page.
type DriftRow struct {
	model.Drift
	Status     string `json:"status"`
	StatusCN   string `json:"statusCn"`
	ApprovalID string `json:"approvalId,omitempty"`
}

// PageData is the server-rendered view model.
type PageData struct {
	DataDir       string
	Tenants       []string
	Tenant        string
	GeneratedAt   string
	Ready         bool
	Hint          string
	Baseline      *model.Baseline
	Report        *model.Report
	Rows          []DriftRow
	Preview       *mock.PreviewResult
	Queue         *model.ApprovalQueue
	Fix           *model.FixReport
	ImpactByDrift map[string]mock.DriftImpact
}

// Server is the drift page HTTP server.
type Server struct {
	svc  *service.Service
	tmpl *template.Template
}

// New parses the embedded page template.
func New(svc *service.Service) (*Server, error) {
	tmpl, err := template.New("page.html").Funcs(template.FuncMap{
		"kindCN": model.KindCN,
		"sevCN":  model.SeverityCN,
		"fmtVal": drift.FormatValue,
		"shortHash": func(s string) string {
			if len(s) > 12 {
				return s[:12] + "…"
			}
			return s
		},
		"dash": func(s string) string {
			if strings.TrimSpace(s) == "" {
				return "—"
			}
			return s
		},
	}).ParseFS(pageFS, "page.html")
	if err != nil {
		return nil, err
	}
	return &Server{svc: svc, tmpl: tmpl}, nil
}

// Handler returns the HTTP handler with all routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "driftguard"})
	})
	mux.HandleFunc("GET /", s.handlePage)
	mux.HandleFunc("GET /api/tenants", s.handleTenants)
	mux.HandleFunc("GET /api/drift", s.handleDrift)
	mux.HandleFunc("GET /api/preview", s.handlePreview)
	mux.HandleFunc("GET /api/approvals", s.handleApprovals)
	mux.HandleFunc("GET /api/baseline", s.handleBaseline)
	mux.HandleFunc("GET /api/fix", s.handleFix)
	return logRequests(mux)
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data := s.buildPageData(r.URL.Query().Get("tenant"))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.ExecuteTemplate(w, "page.html", data); err != nil {
		http.Error(w, "页面渲染失败: "+err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) buildPageData(tenant string) PageData {
	root := s.svc.Root
	tenants, _ := root.Tenants()
	if tenant == "" && len(tenants) > 0 {
		tenant = tenants[0]
	}
	data := PageData{DataDir: root.Dir, Tenants: tenants, Tenant: tenant, Rows: []DriftRow{}, ImpactByDrift: map[string]mock.DriftImpact{}}
	if tenant == "" {
		data.Hint = "尚未发现租户数据。请先运行：go run ./cmd/driftctl demo"
		return data
	}
	if b, err := root.Baselines.Latest(tenant); err == nil {
		data.Baseline = b
	}
	if report, err := root.LoadLatestDriftReport(tenant); err == nil {
		data.Report = report
		data.GeneratedAt = report.GeneratedAt
	}
	var preview mock.PreviewResult
	if err := root.ReadJSON(filepath.Join(root.ReportsDir(tenant), "impact-preview-latest.json"), &preview); err == nil {
		data.Preview = &preview
		for _, di := range preview.DriftImpacts {
			data.ImpactByDrift[di.DriftID] = di
		}
	}
	if queue, err := root.LoadApprovalQueue(tenant); err == nil {
		data.Queue = queue
	}
	if fix, err := root.LoadLatestFixReport(tenant); err == nil {
		data.Fix = fix
	}
	applied := map[string]bool{}
	if data.Fix != nil {
		for _, f := range data.Fix.Applied {
			applied[f.DriftID] = true
		}
	}
	approvalByDrift := map[string]string{}
	if data.Queue != nil {
		for _, item := range data.Queue.Items {
			approvalByDrift[item.DriftID] = item.ApprovalID
		}
	}
	if data.Report != nil {
		for _, d := range data.Report.Drifts {
			row := DriftRow{Drift: d}
			switch {
			case applied[d.ID]:
				row.Status = "auto-fixed"
				row.StatusCN = "已自动修复（基线保留）"
			case approvalByDrift[d.ID] != "":
				row.Status = "pending-approval"
				row.StatusCN = "待审批"
				row.ApprovalID = approvalByDrift[d.ID]
			case d.AutoFixable:
				row.Status = "fixable"
				row.StatusCN = "可自动修复"
			default:
				row.Status = "review"
				row.StatusCN = "待检测流程处理"
			}
			data.Rows = append(data.Rows, row)
		}
	}
	data.Ready = data.Report != nil
	if !data.Ready {
		data.Hint = "已找到基线但还没有漂移报告。请运行：go run ./cmd/driftctl detect --tenant " + tenant
	}
	return data
}

func (s *Server) handleTenants(w http.ResponseWriter, r *http.Request) {
	tenants, err := s.svc.Root.Tenants()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenants": tenants})
}

func (s *Server) handleDrift(w http.ResponseWriter, r *http.Request) {
	tenant := r.URL.Query().Get("tenant")
	report, err := s.svc.Root.LoadLatestDriftReport(tenantOrDefault(s.svc, tenant))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	tenant := tenantOrDefault(s.svc, r.URL.Query().Get("tenant"))
	var preview mock.PreviewResult
	if err := s.svc.Root.ReadJSON(s.svc.Root.ReportsDir(tenant)+"/impact-preview-latest.json", &preview); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, &preview)
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	tenant := tenantOrDefault(s.svc, r.URL.Query().Get("tenant"))
	queue, err := s.svc.Root.LoadApprovalQueue(tenant)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, queue)
}

func (s *Server) handleBaseline(w http.ResponseWriter, r *http.Request) {
	tenant := tenantOrDefault(s.svc, r.URL.Query().Get("tenant"))
	b, err := s.svc.Root.Baselines.Latest(tenant)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleFix(w http.ResponseWriter, r *http.Request) {
	tenant := tenantOrDefault(s.svc, r.URL.Query().Get("tenant"))
	fix, err := s.svc.Root.LoadLatestFixReport(tenant)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, fix)
}

func tenantOrDefault(svc *service.Service, tenant string) string {
	if tenant != "" {
		return tenant
	}
	tenants, err := svc.Root.Tenants()
	if err == nil && len(tenants) > 0 {
		return tenants[0]
	}
	return "acme"
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}
