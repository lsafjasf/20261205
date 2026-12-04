package report

const pageTemplate = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>套餐权益模拟 {{ .Result.ID }}</title>
<style>
:root { --bg:#0f172a; --card:#1e293b; --line:#334155; --text:#e2e8f0; --muted:#94a3b8; --green:#34d399; --red:#f87171; --amber:#fbbf24; --blue:#60a5fa; }
* { box-sizing:border-box; }
body { margin:0; padding:32px; background:var(--bg); color:var(--text); font-family:-apple-system,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif; line-height:1.6; }
.wrap { max-width:1080px; margin:0 auto; }
h1 { font-size:22px; margin:0 0 4px; }
h2 { font-size:16px; margin:28px 0 12px; border-left:4px solid var(--blue); padding-left:10px; }
.sub { color:var(--muted); font-size:13px; margin-bottom:20px; }
.badge { display:inline-block; padding:3px 10px; border-radius:999px; font-size:12px; font-weight:600; margin-right:8px; }
.b-op { background:#1d4ed8; color:#fff; }
.b-status { background:#334155; color:var(--text); }
.b-safe { background:#065f46; color:#d1fae5; }
.banner { border:1px solid var(--amber); background:#422006; color:#fde68a; padding:12px 16px; border-radius:10px; font-size:13px; margin:16px 0; }
.grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(240px,1fr)); gap:14px; }
.card { background:var(--card); border:1px solid var(--line); border-radius:12px; padding:16px; }
.card .label { color:var(--muted); font-size:12px; }
.card .nums { font-size:20px; font-weight:700; margin-top:6px; }
.arrow { color:var(--muted); margin:0 8px; }
.up { color:var(--green); } .down { color:var(--red); }
table { width:100%; border-collapse:collapse; background:var(--card); border:1px solid var(--line); border-radius:12px; overflow:hidden; font-size:13px; }
th,td { text-align:left; padding:10px 12px; border-bottom:1px solid var(--line); vertical-align:top; }
th { color:var(--muted); font-weight:600; background:#172033; }
tr:last-child td { border-bottom:none; }
.tag { display:inline-block; padding:1px 8px; border-radius:6px; font-size:12px; margin:2px 4px 2px 0; }
.tag-add { background:#064e3b; color:#a7f3d0; }
.tag-rm { background:#7f1d1d; color:#fecaca; }
.tag-flat { background:#334155; color:var(--text); }
.warn li { margin-bottom:4px; }
.muted { color:var(--muted); }
code { background:#0b1220; padding:2px 6px; border-radius:6px; font-size:12px; }
.footer { margin-top:32px; padding:16px; border-top:1px solid var(--line); color:var(--muted); font-size:12px; }
</style>
</head>
<body>
<div class="wrap">
  <h1>套餐权益模拟预览</h1>
  <div class="sub">模拟编号 <code>{{ .Result.ID }}</code> · 账户 <code>{{ .Result.AccountID }}</code> · 生成时间 {{ fmtTime .Result.CreatedAt }}</div>
  <div>
    <span class="badge b-op">{{ opName .Result.Operation }}</span>
    <span class="badge b-status">{{ statusName .Result.Status }}</span>
    <span class="badge b-safe">未触碰生产权益 productionTouched=false</span>
  </div>
  {{ if .Result.Warnings }}
  <div class="banner"><strong>注意事项</strong>
    <ul class="warn" style="margin:6px 0 0;padding-left:18px;">
      {{ range .Result.Warnings }}<li>{{ . }}</li>{{ end }}
    </ul>
  </div>
  {{ end }}

  <h2>四维额度变化</h2>
  <div class="grid">
    <div class="card">
      <div class="label">上下文窗口（tokens）</div>
      <div class="nums">{{ .Result.Diff.ContextBefore }}<span class="arrow">→</span><span class="{{ deltaClass .Result.Diff.ContextBefore .Result.Diff.ContextAfter }}">{{ .Result.Diff.ContextAfter }}</span></div>
    </div>
    <div class="card">
      <div class="label">并发额度</div>
      <div class="nums">{{ .Result.Diff.ConcurrencyBefore }}<span class="arrow">→</span><span class="{{ deltaClass .Result.Diff.ConcurrencyBefore .Result.Diff.ConcurrencyAfter }}">{{ .Result.Diff.ConcurrencyAfter }}</span></div>
    </div>
    <div class="card">
      <div class="label">可用模型数量</div>
      <div class="nums">{{ len .Result.Current.Models }}<span class="arrow">→</span>{{ len .Result.Projected.Models }}</div>
    </div>
    <div class="card">
      <div class="label">可用工具数量</div>
      <div class="nums">{{ len .Result.Current.Tools }}<span class="arrow">→</span>{{ len .Result.Projected.Tools }}</div>
    </div>
  </div>

  <h2>模型能力差异（本地 mock）</h2>
  <table>
    <tr><th>变化</th><th>模型</th><th>上下文 / 最大输出</th><th>能力</th></tr>
    {{ range .Result.Diff.ModelsAdded }}
    <tr><td><span class="tag tag-add">新增</span></td><td><strong>{{ .Name }}</strong><br><code>{{ .ID }}</code></td><td>{{ .ContextWindow }} / {{ .MaxOutput }}</td><td>{{ join .Capabilities "、" }}</td></tr>
    {{ end }}
    {{ range .Result.Diff.ModelsRemoved }}
    <tr><td><span class="tag tag-rm">移除</span></td><td><strong>{{ .Name }}</strong><br><code>{{ .ID }}</code></td><td>{{ .ContextWindow }} / {{ .MaxOutput }}</td><td>{{ join .Capabilities "、" }}</td></tr>
    {{ end }}
    {{ if and (not .Result.Diff.ModelsAdded) (not .Result.Diff.ModelsRemoved) }}
    <tr><td colspan="4" class="muted">模型集合无变化</td></tr>
    {{ end }}
  </table>

  <h2>工具变化</h2>
  <div>
    {{ range .Result.Diff.ToolsAdded }}<span class="tag tag-add">＋ {{ toolName $.Catalog . }}</span>{{ end }}
    {{ range .Result.Diff.ToolsRemoved }}<span class="tag tag-rm">－ {{ toolName $.Catalog . }}</span>{{ end }}
    {{ if and (not .Result.Diff.ToolsAdded) (not .Result.Diff.ToolsRemoved) }}<span class="muted">工具集合无变化</span>{{ end }}
  </div>

  {{ if .Result.Grant }}
  <h2>临时授权窗口</h2>
  <div class="card">
    <div><strong>原因：</strong>{{ .Result.Grant.Reason }}</div>
    <div><strong>生效：</strong>{{ fmtTime .Result.Grant.ValidFrom }} <span class="arrow">→</span> <strong>到期：</strong>{{ fmtTime .Result.Grant.ExpiresAt }}</div>
    <div class="muted" style="margin-top:6px;">到期后自动恢复基础权益，无需额外操作</div>
  </div>
  {{ end }}

  <h2>运行中任务影响（按启动快照完成）</h2>
  <table>
    <tr><th>任务</th><th>判定</th><th>说明</th><th>启动快照锁定权益</th></tr>
    {{ range .Result.TaskImpacts }}
    <tr>
      <td><code>{{ .TaskID }}</code><br><span class="muted">模型 {{ .ModelID }}</span></td>
      <td><span class="tag {{ impactClass .Impact }}">{{ impactName .Impact }}</span></td>
      <td>{{ .Message }}</td>
      <td class="muted">快照 <code>{{ .SnapshotID }}</code><br>上下文 {{ .Snapshot.Entitlements.ContextWindow }} · 并发 {{ .Snapshot.Entitlements.Concurrency }}<br>模型 {{ join .Snapshot.Entitlements.Models ", " }}<br>工具 {{ join .Snapshot.Entitlements.Tools ", " }}</td>
    </tr>
    {{ end }}
    {{ if not .Result.TaskImpacts }}
    <tr><td colspan="4" class="muted">当前没有运行中的任务</td></tr>
    {{ end }}
  </table>

  <div class="footer">
    本页面完全由模拟结果 JSON（{{ .Result.ID }}.json）渲染输出，不读取生产权益、不产生任何生产变更。<br>
    模拟仅用于预览，权益须经审批通过后生成正式变更记录（changes/*.json）方可生效；被拒绝的模拟不会修改任何生产数据。
  </div>
</div>
</body>
</html>`
