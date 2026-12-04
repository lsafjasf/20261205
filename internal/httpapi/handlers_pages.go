package httpapi

import (
	"io"
	"net/http"
	"time"

	"audit-export/internal/chain"
	"audit-export/internal/page"
)

// requirePage enforces a permission for HTML routes and renders a
// styled error page instead of JSON on failure.
func (s *Server) requirePage(perm string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal := s.RBAC.ResolveFromHeaders(r.Header.Get("Authorization"), r.Header.Get("X-Audit-Role"))
		if !principal.Authenticated() {
			renderPageError(w, http.StatusUnauthorized, "需要登录凭据",
				"审计页按权限开放：请通过 X-Audit-Role 头（如 auditor/admin/viewer）或 Bearer 演示令牌访问。",
				"anonymous")
			return
		}
		if !principal.Can(perm) {
			renderPageError(w, http.StatusForbidden, "权限不足",
				"角色 "+principal.Role+" 不具备 "+perm+" 权限，无法查看该审计回执页。",
				principal.Role)
			return
		}
		h(w, r.WithContext(withPrincipal(r.Context(), principal)))
	}
}

func renderPageError(w http.ResponseWriter, status int, title, message, role string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, page.RenderError(status, title, message, role))
}

func (s *Server) indexPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		renderPageError(w, http.StatusNotFound, "页面不存在", "没有该路由：请访问 /audit 或 /receipts/{exportID}。", "anonymous")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, landingHTML())
}

func (s *Server) auditPage(w http.ResponseWriter, r *http.Request) {
	principal := principalFrom(r.Context())
	events := s.Store.List()
	masked := s.Masker.MaskEvents(events)
	samples, err := s.Exporter.AnomalySamples(r.Context())
	if err != nil {
		renderPageError(w, http.StatusBadGateway, "本地 mock 不可用", err.Error(), principal.Role)
		return
	}
	chains := chain.Aggregate(masked, samples)
	anomalousCount := 0
	for _, ch := range chains {
		if ch.HasAnomaly {
			anomalousCount++
		}
	}
	data := page.OverviewData{
		Title:          "操作审计总览",
		GeneratedAt:    time.Now().UTC(),
		PrincipalID:    principal.ID,
		PrincipalRole:  principal.Role,
		Chains:         chains,
		Samples:        samples,
		Deletions:      s.Store.Deletions(),
		EventCount:     len(events),
		AnomalousCount: anomalousCount,
	}
	rendered, err := page.RenderOverview(data)
	renderPage(w, rendered, err)
}

func (s *Server) receiptPage(w http.ResponseWriter, r *http.Request) {
	principal := principalFrom(r.Context())
	exportID := r.PathValue("exportID")
	receipt, ok := s.Exporter.Ledger.Get(exportID)
	if !ok {
		renderPageError(w, http.StatusNotFound, "回执不存在", "找不到导出回执 "+exportID+"，请先通过 POST /api/exports 生成版本。", principal.Role)
		return
	}
	bundle, err := s.Exporter.LoadBundle(exportID)
	if err != nil {
		renderPageError(w, http.StatusInternalServerError, "回执内容缺失", err.Error(), principal.Role)
		return
	}
	data := page.ReceiptData{
		Receipt:       &receipt,
		Bundle:        bundle,
		PrincipalID:   principal.ID,
		PrincipalRole: principal.Role,
	}
	rendered, err := page.RenderReceipt(data)
	renderPage(w, rendered, err)
}

func renderPage(w http.ResponseWriter, rendered string, err error) {
	if err != nil {
		http.Error(w, "render audit page failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, rendered)
}

func landingHTML() string {
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>操作审计导出服务</title>
<style>body{margin:0;font-family:-apple-system,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;background:#0b1220;color:#e6edf7;min-height:100vh;display:flex;align-items:center;justify-content:center}
.card{background:#151f33;border:1px solid #2b3a57;border-radius:16px;padding:40px 44px;max-width:720px;box-shadow:0 24px 70px rgba(0,0,0,.45)}
h1{margin:0 0 10px;font-size:28px}.sub{color:#8fa3c0;margin:0 0 22px}
a{color:#60a5fa;text-decoration:none}a:hover{text-decoration:underline}
ul{line-height:2.1;padding-left:22px}.tag{display:inline-block;background:#1c2942;border:1px solid #2b3a57;border-radius:999px;padding:2px 12px;font-size:12px;color:#bfdbfe;margin:2px 4px 2px 0}
code{background:#0d1626;border:1px solid #2b3a57;border-radius:5px;padding:1px 6px;font-size:.9em}</style></head>
<body><div class="card">
<h1>🛡️ 操作审计导出</h1>
<p class="sub">Go 1.24 标准库服务 · 按调用链汇总模型 / 检索 / 工具 / 权限事件 · 敏感字段脱敏并保留哈希关联 · 全量与增量版本 · 字段白名单删除 · 按权限回执审计页</p>
<div><span class="tag">model</span><span class="tag">retrieval</span><span class="tag">tool</span><span class="tag">permission</span><span class="tag">incremental</span><span class="tag">masking</span><span class="tag">RBAC</span></div>
<ul>
<li>审计页（需 <code>audit:view</code>）：<a href="/audit">/audit</a>，请求头加 <code>X-Audit-Role: auditor</code></li>
<li>导出回执页：先 <code>POST /api/exports</code>，再打开 <code>/receipts/export-v1</code>（同样需要权限）</li>
<li>调用链 API：<a href="/api/chains">/api/chains</a> · 异常关联：<a href="/api/anomalies">/api/anomalies</a></li>
<li>健康检查：<a href="/healthz">/healthz</a>（公开）</li>
</ul>
<p class="sub" style="margin-bottom:0">演示角色：<code>viewer</code>（只读）· <code>auditor</code>（可导出/写入）· <code>admin</code>（可删除）；或使用 Bearer 令牌 demo-token-viewer / demo-token-auditor / demo-token-admin。</p>
</div></body></html>`
}
