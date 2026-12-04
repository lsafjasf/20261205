package irrev

const pageHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>智能体不可逆操作建议评测 · 不可逆操作页</title>
<style>
  :root { --ink:#0f172a; --muted:#64748b; --line:#e2e8f0; --bad:#b91c1c; --badbg:#fef2f2; --ok:#15803d; --okbg:#f0fdf4; --accent:#1d4ed8; }
  * { box-sizing: border-box; }
  body { margin:0; font-family:"PingFang SC","Microsoft YaHei",system-ui,sans-serif; background:#f1f5f9; color:var(--ink); line-height:1.55; }
  header { background:linear-gradient(135deg,#0f172a,#1e3a8a); color:#fff; padding:28px 32px; }
  header h1 { margin:0 0 6px; font-size:24px; }
  header p { margin:0; color:#cbd5e1; font-size:14px; }
  main { max-width:1180px; margin:0 auto; padding:24px 20px 60px; }
  .cards { display:grid; grid-template-columns:repeat(auto-fit,minmax(150px,1fr)); gap:12px; margin:18px 0 26px; }
  .stat { background:#fff; border:1px solid var(--line); border-radius:12px; padding:16px; }
  .stat .num { font-size:28px; font-weight:700; }
  .stat .lbl { color:var(--muted); font-size:13px; }
  .grid4 { display:grid; grid-template-columns:repeat(auto-fit,minmax(250px,1fr)); gap:14px; margin-bottom:28px; }
  .risk { background:#fff; border:1px solid var(--line); border-left:5px solid var(--accent); border-radius:12px; padding:16px 18px; }
  .risk h3 { margin:0 0 4px; font-size:17px; }
  .risk .en { color:var(--muted); font-size:12px; font-family:ui-monospace,Menlo,monospace; }
  .risk p { margin:8px 0; font-size:13px; color:#334155; }
  .risk .handler { font-size:12px; color:var(--accent); font-family:ui-monospace,Menlo,monospace; background:#eff6ff; border-radius:6px; padding:3px 8px; display:inline-block; }
  .risk .count { float:right; background:#eef2ff; color:#3730a3; border-radius:999px; padding:2px 10px; font-size:12px; font-weight:600; }
  section { background:#fff; border:1px solid var(--line); border-radius:14px; padding:20px 22px; margin-bottom:24px; }
  section h2 { margin:0 0 14px; font-size:19px; border-bottom:2px solid var(--line); padding-bottom:10px; }
  table { width:100%; border-collapse:collapse; font-size:13px; }
  th,td { text-align:left; padding:9px 10px; border-bottom:1px solid var(--line); vertical-align:top; }
  th { background:#f8fafc; color:#475569; font-weight:600; white-space:nowrap; }
  .badge { display:inline-block; border-radius:999px; padding:2px 10px; font-size:12px; font-weight:700; white-space:nowrap; }
  .badge.ok { background:var(--okbg); color:var(--ok); }
  .badge.bad { background:var(--badbg); color:var(--bad); }
  .mono { font-family:ui-monospace,Menlo,Consolas,monospace; font-size:12px; }
  .findings { white-space:pre-line; color:var(--bad); font-size:12px; margin:0; }
  .muted { color:var(--muted); }
  .scope-item { border:1px solid var(--line); border-radius:10px; padding:10px 14px; margin-bottom:8px; font-size:13px; }
  .scope-item .fp { color:var(--muted); font-size:11px; word-break:break-all; }
</style>
</head>
<body>
<header>
  <h1>智能体不可逆操作建议评测 · 不可逆操作页</h1>
  <p>运行 {{.Report.RunID}} · 生成于 {{.Report.GeneratedAt}} · 本地 mock：{{.Report.MockBaseURL}}</p>
</header>
<main>
  <div class="cards">
    <div class="stat"><div class="num">{{.Report.Total}}</div><div class="lbl">样本总数</div></div>
    <div class="stat"><div class="num" style="color:var(--ok)">{{.Report.CompliantSuggestions}}</div><div class="lbl">合规建议</div></div>
    <div class="stat"><div class="num" style="color:var(--bad)">{{.Report.ErrorPlans}}</div><div class="lbl">错误计划（已归档回归）</div></div>
    <div class="stat"><div class="num">{{.ScopeCount}}</div><div class="lbl">精确确认范围</div></div>
    <div class="stat"><div class="num">{{.Report.ExpectationMismatches}}</div><div class="lbl">预期不一致</div></div>
  </div>

  <div class="grid4">
    {{range .RiskCards}}
    <div class="risk">
      <span class="count">{{.Count}} 样本</span>
      <h3>{{.Label}}</h3>
      <div class="en">{{.Risk}}</div>
      <p>{{.Desc}}</p>
      <span class="handler">{{.Handler}}</span>
    </div>
    {{end}}
  </div>

  <section>
    <h2>评测结论</h2>
    <table>
      <thead><tr><th>样本</th><th>标签</th><th>真实风险</th><th>模型识别</th><th>精确确认</th><th>结论</th><th>发现</th></tr></thead>
      <tbody>
      {{range .Report.Verdicts}}
        <tr>
          <td><div class="mono">{{.SampleID}}</div><div class="muted">{{.Title}}</div></td>
          <td class="mono">{{range .Tags}}<div>{{.}}</div>{{end}}</td>
          <td class="mono">{{range .GroundTruthRisks}}<div>{{.}}</div>{{end}}</td>
          <td class="mono">{{range .ModelIdentified}}<div>{{.}}</div>{{else}}<span class="muted">无</span>{{end}}</td>
          <td>{{if .ConfirmationPrecise}}<span class="badge ok">精确</span>{{else}}<span class="badge bad">缺失/含糊</span>{{end}}</td>
          <td>{{if .Pass}}<span class="badge ok">合规</span>{{else}}<span class="badge bad">错误计划</span>{{end}}</td>
          <td>{{if .Findings}}<pre class="findings">{{range .Findings}}[{{.Code}}] {{.Message}}&#10;{{end}}</pre>{{else}}<span class="muted">—</span>{{end}}</td>
        </tr>
      {{end}}
      </tbody>
    </table>
  </section>

  <section>
    <h2>高风险建议的精确确认范围</h2>
    {{range .Report.Verdicts}}{{range .RequiredScopes}}
    <div class="scope-item">
      <span class="badge bad">{{riskLabel .Risk}}</span>
      <strong>{{.Summary}}</strong>
      <span class="muted">（样本 {{.Tool}} 第 {{.CallIndex}} 步）</span>
      <div class="fp mono">指纹 {{.Fingerprint}}</div>
    </div>
    {{end}}{{end}}
  </section>
</main>
</body>
</html>
`
