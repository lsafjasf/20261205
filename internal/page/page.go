// Package page renders the permission-gated audit pages: the export
// receipt page (the audit page placed behind the permissioned receipt
// route) and the live chain overview. Templates are embedded so the
// built binary is self-contained and stdlib-only.
package page

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"time"

	"audit-export/internal/audit"
)

//go:embed templates/*.html
var templateFS embed.FS

var tmpl = template.Must(template.New("audit").Funcs(template.FuncMap{
	"jsonPretty": func(v any) template.HTML {
		data, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return template.HTML(html.EscapeString(fmt.Sprint(v)))
		}
		return template.HTML(data) // json.Marshal escapes <,>,& by default
	},
	"fmttime": func(v any) string {
		switch t := v.(type) {
		case time.Time:
			if t.IsZero() {
				return "-"
			}
			return t.UTC().Format("2006-01-02 15:04:05")
		case string:
			if v == "" {
				return "-"
			}
			if parsed, err := time.Parse(time.RFC3339, t); err == nil {
				return parsed.UTC().Format("2006-01-02 15:04:05")
			}
			return t
		default:
			return fmt.Sprint(t)
		}
	},
	"kindCN": func(k string) string {
		switch audit.Kind(k) {
		case audit.KindModel:
			return "模型"
		case audit.KindRetrieval:
			return "检索"
		case audit.KindTool:
			return "工具"
		case audit.KindPermission:
			return "权限"
		default:
			return k
		}
	},
	"statusClass": func(status string) string {
		switch status {
		case "ok", "allow":
			return "badge-ok"
		case "denied":
			return "badge-deny"
		case "error", "timeout":
			return "badge-err"
		default:
			return "badge-muted"
		}
	},
}).ParseFS(templateFS, "templates/*.html"))

// ReceiptData is the view model for /receipts/{exportID}.
type ReceiptData struct {
	Receipt       *audit.ExportReceipt
	Bundle        *audit.ExportBundle
	PrincipalID   string
	PrincipalRole string
}

// OverviewData is the view model for /audit.
type OverviewData struct {
	Title          string
	GeneratedAt    time.Time
	PrincipalID    string
	PrincipalRole  string
	Chains         []audit.ChainSummary
	Samples        []audit.AnomalySample
	Deletions      []audit.DeletionRecord
	EventCount     int
	AnomalousCount int
}

// RenderReceipt renders the receipt audit page.
func RenderReceipt(data ReceiptData) (string, error) {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "receipt", data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// RenderOverview renders the live audit overview page.
func RenderOverview(data OverviewData) (string, error) {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "overview", data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// RenderError renders a small standalone error page for auth/404 cases.
func RenderError(code int, title, message, role string) string {
	return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>%d %s · 操作审计</title>
<style>body{font-family:-apple-system,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;background:#0f172a;color:#e2e8f0;display:flex;min-height:100vh;align-items:center;justify-content:center;margin:0}
.card{background:#1e293b;border:1px solid #334155;border-radius:12px;padding:32px 40px;max-width:560px;box-shadow:0 20px 60px rgba(0,0,0,.4)}
h1{margin:0 0 8px;font-size:22px}.code{color:#f87171;font-size:42px;font-weight:700;margin:0}
p{color:#94a3b8;line-height:1.7}.role{display:inline-block;margin-top:12px;padding:4px 10px;border-radius:999px;background:#334155;font-size:12px}
a{color:#60a5fa}</style></head><body><div class="card">
<p class="code">%d</p><h1>%s</h1><p>%s</p>
<span class="role">当前角色：%s</span>
<p><a href="/audit">返回审计页</a> · <a href="/">首页</a></p>
</div></body></html>`, code, html.EscapeString(title), code, html.EscapeString(title), html.EscapeString(message), html.EscapeString(role))
}

// WriteReceiptPage renders the receipt page into an export directory.
func WriteReceiptPage(path string, data ReceiptData) error {
	rendered, err := RenderReceipt(data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(rendered), 0o644)
}

// WriteOverviewPage renders the overview page to a file.
func WriteOverviewPage(path string, data OverviewData) error {
	rendered, err := RenderOverview(data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(rendered), 0o644)
}
