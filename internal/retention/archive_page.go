package retention

import (
	"html/template"
	"net/http"
	"time"
)

type archivePageData struct {
	Policy      Policy
	Entries     []ArchiveEntry
	Holds       []LegalHold
	GeneratedAt time.Time
}

type archiveDetailData struct {
	Policy      Policy
	Entry       ArchiveEntry
	GeneratedAt time.Time
}

var kindLabels = map[Kind]string{
	KindSession:    "会话",
	KindPrompt:     "提示词",
	KindAttachment: "附件",
	KindEvalSample: "评测样本",
}

var pageFunctions = template.FuncMap{
	"kindLabel": func(kind Kind) string {
		if label, ok := kindLabels[kind]; ok {
			return label
		}
		return string(kind)
	},
	"statusLabel": func(status RecordStatus) string {
		if status == RecordPurged {
			return "已清除"
		}
		return "留存中"
	},
	"holdStatusLabel": func(status HoldStatus) string {
		if status == HoldReleased {
			return "已释放"
		}
		return "有效"
	},
	"formatTime": func(value time.Time) string {
		return value.UTC().Format("2006-01-02 15:04 UTC")
	},
	"deref": func(value *time.Time) time.Time {
		if value == nil {
			return time.Time{}
		}
		return *value
	},
}

var archiveIndexTemplate = template.Must(template.New("archive-index").Funcs(pageFunctions).Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>AI 数据留存档案</title>
  <style>
    :root { color-scheme: light; --ink:#17211b; --muted:#5f6d64; --line:#dbe3dc; --paper:#f5f7f3; --accent:#176b4d; --danger:#a33a32; }
    body { margin:0; background:var(--paper); color:var(--ink); font:15px/1.55 ui-sans-serif, system-ui, sans-serif; }
    main { max-width:1180px; margin:0 auto; padding:36px 20px 64px; }
    h1 { margin:0; font-size:30px; letter-spacing:-.02em; }
    .sub { color:var(--muted); margin:8px 0 26px; }
    .policy { display:grid; grid-template-columns:repeat(5,minmax(0,1fr)); gap:12px; margin:0 0 28px; }
    .card { background:#fff; border:1px solid var(--line); border-radius:12px; padding:14px 16px; }
    .label { color:var(--muted); font-size:12px; text-transform:uppercase; letter-spacing:.05em; }
    .value { font-size:23px; font-weight:650; margin-top:3px; }
    .panel { background:#fff; border:1px solid var(--line); border-radius:14px; overflow:hidden; }
    .panel-head { display:flex; justify-content:space-between; align-items:center; padding:15px 18px; border-bottom:1px solid var(--line); }
    table { border-collapse:collapse; width:100%; }
    th, td { text-align:left; padding:12px 14px; border-bottom:1px solid #edf0ed; vertical-align:top; }
    th { color:var(--muted); font-size:12px; text-transform:uppercase; letter-spacing:.04em; background:#fafbf9; }
    tr:last-child td { border-bottom:0; }
    .mono { font-family:ui-monospace, SFMono-Regular, Menlo, monospace; font-size:13px; }
    .badge { display:inline-block; padding:2px 9px; border-radius:999px; font-size:12px; background:#e8f3ec; color:var(--accent); }
    .badge.purged { background:#f7e9e7; color:var(--danger); }
    a { color:var(--accent); text-decoration:none; font-weight:600; }
    .empty { color:var(--muted); text-align:center; padding:38px; }
    .muted { color:var(--muted); }
    @media (max-width:760px) { .policy { grid-template-columns:repeat(2,minmax(0,1fr)); } table { font-size:13px; } .hide-sm { display:none; } }
  </style>
</head>
<body><main>
  <h1>AI 数据留存档案</h1>
  <p class="sub">只读视图 · 生成的 UTC 时间 {{formatTime .GeneratedAt}} · 清除后的内容不可恢复</p>
  <section class="policy" aria-label="留存策略">
    <div class="card"><div class="label">会话</div><div class="value">{{.Policy.SessionDays}} 天</div></div>
    <div class="card"><div class="label">提示词</div><div class="value">{{.Policy.PromptDays}} 天</div></div>
    <div class="card"><div class="label">附件</div><div class="value">{{.Policy.AttachmentDays}} 天</div></div>
    <div class="card"><div class="label">评测样本</div><div class="value">{{.Policy.EvalSampleDays}} 天</div></div>
    <div class="card"><div class="label">清理批量</div><div class="value">{{.Policy.BatchSize}} 条</div></div>
  </section>
  <section class="panel">
    <div class="panel-head"><strong>数据记录</strong><span class="mono">{{len .Entries}} 条</span></div>
    {{if .Entries}}
    <table>
      <thead><tr><th>ID</th><th>类型</th><th>主体</th><th class="hide-sm">创建</th><th>到期</th><th>状态</th><th>法律保留</th><th></th></tr></thead>
      <tbody>{{range .Entries}}
        <tr>
          <td class="mono">{{.ID}}</td>
          <td>{{kindLabel .Kind}}</td>
          <td>{{if .SubjectID}}{{.SubjectID}}{{else}}<span class="muted">—</span>{{end}}</td>
          <td class="hide-sm mono">{{formatTime .CreatedAt}}</td>
          <td class="mono">{{formatTime .ExpiresAt}}</td>
          <td><span class="badge {{if eq .Status "purged"}}purged{{end}}">{{statusLabel .Status}}</span></td>
          <td>{{if .ActiveHolds}}<span class="badge">{{len .ActiveHolds}} 项有效</span>{{else}}—{{end}}</td>
          <td><a href="/archive/{{.ID}}">查看</a></td>
        </tr>
      {{end}}</tbody>
    </table>
    {{else}}<div class="empty">还没有数据记录。</div>{{end}}
  </section>
  <section class="panel" style="margin-top:24px">
    <div class="panel-head"><strong>法律保留记录</strong><span class="mono">{{len .Holds}} 项</span></div>
    {{if .Holds}}
    <table>
      <thead><tr><th>保留 ID</th><th>记录 ID</th><th>原因</th><th>创建人</th><th>状态</th></tr></thead>
      <tbody>{{range .Holds}}<tr><td class="mono">{{.ID}}</td><td class="mono">{{.RecordID}}</td><td>{{.Reason}}</td><td>{{.CreatedBy}}</td><td>{{holdStatusLabel .Status}}</td></tr>{{end}}</tbody>
    </table>
    {{else}}<div class="empty">没有法律保留记录。</div>{{end}}
  </section>
</main></body></html>`))

var archiveDetailTemplate = template.Must(template.New("archive-detail").Funcs(pageFunctions).Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.Entry.ID}} · AI 数据留存档案</title>
  <style>
    :root { color-scheme:light; --ink:#17211b; --muted:#5f6d64; --line:#dbe3dc; --paper:#f5f7f3; --accent:#176b4d; --danger:#a33a32; }
    body { margin:0; background:var(--paper); color:var(--ink); font:15px/1.55 ui-sans-serif, system-ui, sans-serif; }
    main { max-width:900px; margin:0 auto; padding:36px 20px 64px; }
    .back { color:var(--accent); text-decoration:none; font-weight:600; }
    h1 { font-size:28px; margin:16px 0 4px; overflow-wrap:anywhere; }
    .sub { color:var(--muted); margin:0 0 24px; }
    .panel { background:#fff; border:1px solid var(--line); border-radius:14px; padding:6px 18px; }
    dl { display:grid; grid-template-columns:180px 1fr; margin:0; }
    dt, dd { margin:0; padding:12px 0; border-bottom:1px solid #edf0ed; }
    dt { color:var(--muted); }
    dd { overflow-wrap:anywhere; }
    dl > :nth-last-child(-n+2) { border-bottom:0; }
    .notice { margin:0 0 20px; padding:14px 16px; border-radius:12px; background:#f7e9e7; color:var(--danger); border:1px solid #ecd4d0; }
    .notice.ok { background:#e8f3ec; color:var(--accent); border-color:#d3e8db; }
    .mono { font-family:ui-monospace, SFMono-Regular, Menlo, monospace; font-size:13px; }
    .badge { display:inline-block; padding:2px 9px; border-radius:999px; font-size:12px; background:#e8f3ec; color:var(--accent); }
    .badge.purged { background:#f7e9e7; color:var(--danger); }
    h2 { margin:28px 0 10px; font-size:18px; }
  </style>
</head>
<body><main>
  <a class="back" href="/archive">← 返回档案</a>
  <h1>{{.Entry.ID}}</h1>
  <p class="sub">{{kindLabel .Entry.Kind}} · 档案只读视图 · {{formatTime .GeneratedAt}}</p>
  {{if eq .Entry.Status "purged"}}
  <div class="notice">内容已于 {{formatTime (deref .Entry.PurgedAt)}} 清除，无法恢复。法律保留不能还原已清除内容。</div>
  {{else}}
  <div class="notice ok">记录留存中。档案页仅展示元数据，不展示原始内容。</div>
  {{end}}
  <section class="panel"><dl>
    <dt>类型</dt><dd>{{kindLabel .Entry.Kind}}</dd>
    <dt>主体 ID</dt><dd class="mono">{{if .Entry.SubjectID}}{{.Entry.SubjectID}}{{else}}—{{end}}</dd>
    <dt>创建时间</dt><dd class="mono">{{formatTime .Entry.CreatedAt}}</dd>
    <dt>到期时间</dt><dd class="mono">{{formatTime .Entry.ExpiresAt}}</dd>
    <dt>留存期限</dt><dd>{{.Entry.RetentionDays}} 天</dd>
    <dt>状态</dt><dd><span class="badge {{if eq .Entry.Status "purged"}}purged{{end}}">{{statusLabel .Entry.Status}}</span></dd>
    <dt>内容可用性</dt><dd>{{if .Entry.ContentAvailable}}可用{{else}}不可用（已清除或为空）{{end}}</dd>
    <dt>清除批次</dt><dd class="mono">{{if .Entry.DeletionBatchID}}{{.Entry.DeletionBatchID}}{{else}}—{{end}}</dd>
  </dl></section>
  <h2>有效法律保留</h2>
  <section class="panel">{{if .Entry.ActiveHolds}}<dl>{{range .Entry.ActiveHolds}}
    <dt class="mono">{{.ID}}</dt><dd>{{.Reason}} · {{.CreatedBy}} · {{formatTime .CreatedAt}}</dd>
  {{end}}</dl>{{else}}<p style="padding:14px 0;color:var(--muted)">无有效法律保留。</p>{{end}}</section>
  <h2>当前策略</h2>
  <section class="panel"><dl>
    <dt>会话 / 提示词</dt><dd>{{.Policy.SessionDays}} 天 / {{.Policy.PromptDays}} 天</dd>
    <dt>附件 / 评测样本</dt><dd>{{.Policy.AttachmentDays}} 天 / {{.Policy.EvalSampleDays}} 天</dd>
    <dt>批量大小</dt><dd>{{.Policy.BatchSize}} 条</dd>
  </dl></section>
</main></body></html>`))

func handleArchivePage(service *Service, detail bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		generatedAt := time.Now().UTC()
		if !detail {
			entries, err := service.Archive(actorFrom(r))
			if err != nil {
				writePageError(w, http.StatusInternalServerError, "档案读取失败")
				return
			}
			data := archivePageData{
				Policy:      service.Policy(),
				Entries:     entries,
				Holds:       service.Holds(),
				GeneratedAt: generatedAt,
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if err := archiveIndexTemplate.Execute(w, data); err != nil {
				writePageError(w, http.StatusInternalServerError, "档案渲染失败")
			}
			return
		}
		entry, err := service.ArchiveEntry(r.PathValue("id"), actorFrom(r))
		if err != nil {
			if code, ok := errorCode(err); ok && code == CodeNotFound {
				writePageError(w, http.StatusNotFound, "未找到该档案记录")
				return
			}
			writePageError(w, http.StatusInternalServerError, "档案读取失败")
			return
		}
		data := archiveDetailData{
			Policy:      service.Policy(),
			Entry:       entry,
			GeneratedAt: generatedAt,
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := archiveDetailTemplate.Execute(w, data); err != nil {
			writePageError(w, http.StatusInternalServerError, "档案渲染失败")
		}
	}
}

func writePageError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte("<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\"><title>" +
		message + "</title></head><body style=\"font-family:system-ui;padding:40px\"><h1>" +
		message + "</h1><p><a href=\"/archive\">返回档案</a></p></body></html>"))
}
