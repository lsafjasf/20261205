package server

const pageTemplate = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>幻觉评测报告</title>
  <style>
    :root { color-scheme: light; }
    body { font-family: -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
           margin: 0; padding: 2rem; background: #f6f7f9; color: #1f2933; }
    h1 { margin: 0 0 .5rem; font-size: 1.5rem; }
    h2 { margin: 1.8rem 0 .8rem; font-size: 1.15rem; }
    .meta { color: #52606d; font-size: .9rem; margin-bottom: 1rem; }
    .badge { display: inline-block; padding: .15rem .55rem; border-radius: 999px;
             font-size: .8rem; font-weight: 600; }
    .high { background: #d3f9d8; color: #1b6b32; }
    .low { background: #ffe3e3; color: #c92a2a; }
    .error { color: #c92a2a; font-weight: 600; }
    .pass { color: #1b6b32; font-weight: 600; }
    .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
            gap: 1rem; margin-bottom: 1.2rem; }
    .card, table { background: #fff; border: 1px solid #e4e7eb; border-radius: .6rem; }
    .card { padding: 1rem; }
    .card .num { font-size: 1.6rem; font-weight: 700; }
    table { width: 100%; border-collapse: collapse; font-size: .88rem; }
    th, td { text-align: left; padding: .6rem .7rem; border-bottom: 1px solid #eef0f2;
             vertical-align: top; }
    th { background: #f1f3f5; font-weight: 600; }
    details { margin: .2rem 0; }
    summary { cursor: pointer; font-weight: 600; }
    .evidence { margin: .4rem 0 0; padding-left: 1rem; }
    .evidence li { margin-bottom: .35rem; }
    .locator { color: #6a3da3; font-family: ui-monospace, monospace; font-size: .82rem; }
    .reasons { background: #fff5f5; border: 1px solid #ffc9c9; border-radius: .6rem;
               padding: .8rem 1rem; }
    code { background: #eef0f2; padding: .05rem .3rem; border-radius: .25rem; }
  </style>
</head>
<body>
  <h1>幻觉评测报告</h1>
  <div class="meta">
    生成时间：{{.GeneratedAt}} · 引擎：{{.Engine.Language}} {{.Engine.Version}}（纯标准库：{{.Engine.StdlibOnly}}）
    · 模型：{{.Model.Mode}} / {{.Model.Provider}} · 调用次数：{{.Model.Calls}}
    · 样本数：{{.SampleCount}}
  </div>
  <p>
    总体置信度：
    {{if .LowConfidence}}<span class="badge low">低置信</span>{{else}}<span class="badge high">高置信</span>{{end}}
  </p>
  {{if .LowConfidence}}
  <div class="reasons">
    <strong>低置信原因：</strong>
    <ul>{{range .LowConfidenceReasons}}<li>{{.}}</li>{{end}}</ul>
  </div>
  {{end}}

  <h2>分类汇总（四类独立判定）</h2>
  <div class="grid">
    {{range .Categories}}
    <div class="card">
      <strong>{{.Label}}</strong>
      <div class="meta">{{.Category}}</div>
      <div class="num">{{pct .ErrorRate}}</div>
      <div class="meta">错误 {{.Errors}} / 样本 {{.Samples}} · 通过 {{.Passes}}</div>
      {{if .LowConfidence}}<span class="badge low">低置信</span>{{else}}<span class="badge high">高置信</span>{{end}}
    </div>
    {{end}}
  </div>

  <h2>判定明细与证据定位</h2>
  <table>
    <thead>
      <tr><th>样本</th><th>类别</th><th>结论</th><th>理由</th><th>证据</th><th>置信度</th></tr>
    </thead>
    <tbody>
    {{range .Judgments}}
      <tr>
        <td>{{.SampleID}}</td>
        <td>{{.Label}}</td>
        <td class="{{if eq (printf "%s" .Verdict) "error"}}error{{else}}pass{{end}}">
          {{if eq (printf "%s" .Verdict) "error"}}错误{{else}}通过{{end}}
        </td>
        <td>{{.Reason}}</td>
        <td>
          {{if .Evidence}}
          <details {{if eq (printf "%s" .Verdict) "error"}}open{{end}}>
            <summary>{{len .Evidence}} 条证据</summary>
            <ul class="evidence">
              {{range .Evidence}}
              <li>
                <span class="locator">[{{.SourceType}}] {{.Locator}}</span><br>
                {{.Excerpt}}
              </li>
              {{end}}
            </ul>
          </details>
          {{else}}<span class="meta">无适用证据</span>{{end}}
        </td>
        <td>{{if .LowConfidence}}<span class="badge low">低</span>{{else}}<span class="badge high">高</span>{{end}}</td>
      </tr>
    {{end}}
    </tbody>
  </table>
  <p class="meta">
    接口：<code>GET /api/report</code> 返回完整报告，<code>GET /api/judgments</code>
    仅返回判定明细，<code>GET /healthz</code> 为健康检查。
  </p>
</body>
</html>`
