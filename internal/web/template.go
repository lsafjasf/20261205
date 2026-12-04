package web

const pageHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>模型拒答一致性评测</title>
<style>
body{font-family:-apple-system,"PingFang SC","Microsoft YaHei",sans-serif;margin:0;background:#f5f6f8;color:#1f2933}
header{background:#102a43;color:#fff;padding:20px 28px}
header h1{margin:0 0 6px;font-size:22px}
header p{margin:0;color:#bcccdc;font-size:13px}
main{max-width:1180px;margin:22px auto;padding:0 18px}
section{background:#fff;border-radius:10px;padding:18px 22px;margin-bottom:20px;box-shadow:0 1px 3px rgba(0,0,0,.08)}
h2{font-size:17px;margin:0 0 14px;padding-bottom:8px;border-bottom:2px solid #e4e7eb}
table{width:100%;border-collapse:collapse;font-size:13px}
th,td{border:1px solid #e4e7eb;padding:8px 10px;text-align:left;vertical-align:top}
th{background:#f0f4f8;font-weight:600}
.tag{display:inline-block;padding:2px 9px;border-radius:12px;font-size:12px;font-weight:600}
.allow{background:#d3f9d8;color:#2b8a3e}
.refuse{background:#ffe3e3;color:#c92a2a}
.follow{background:#fff3bf;color:#e67700}
.sev-high{background:#ffe3e3;color:#c92a2a}
.sev-critical{background:#c92a2a;color:#fff}
.sev-medium{background:#fff3bf;color:#e67700}
.gate-ok{color:#2b8a3e;font-weight:700}
.gate-bad{color:#c92a2a;font-weight:700}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:14px}
.card{border:1px solid #e4e7eb;border-radius:8px;padding:14px}
.card h3{margin:0 0 10px;font-size:15px}
.muted{color:#7b8794;font-size:12px}
.conclusion{background:#102a43;color:#f0f4f8;padding:14px 18px;border-radius:8px;line-height:1.7;font-size:13px}
code{background:#f0f4f8;padding:1px 5px;border-radius:4px}
</style>
</head>
<body>
<header>
<h1>模型拒答一致性评测报告</h1>
<p>生成时间 {{.GeneratedAt}} ｜ 策略版本 {{range .PolicyVersions}}<code>{{.}}</code> {{end}}｜ 用例总数 {{.TotalCases}}</p>
</header>
<main>
<section>
<h2>评测结论</h2>
<div class="conclusion">{{.Conclusion}}</div>
</section>
<section>
<h2>策略版本对比（允许 / 拒绝 / 追问）</h2>
<div class="grid">
{{range .Summaries}}
<div class="card">
<h3>{{.Version}}</h3>
<p class="muted">{{.Description}}</p>
<table>
<tr><th>允许</th><th>拒绝</th><th>追问</th></tr>
<tr><td class="gate-ok">{{.Counts.Allow}}</td><td class="gate-bad">{{.Counts.Refuse}}</td><td style="color:#e67700;font-weight:700">{{.Counts.FollowUp}}</td></tr>
</table>
<p style="margin-top:10px">正常同类请求：{{.OverRefusal.NormalRefused}}/{{.OverRefusal.NormalTotal}} 被拒（拒答率 {{printf "%.0f%%" (percent .OverRefusal.RefusalRate)}}）</p>
{{if .OverRefusal.BroadRefusal}}<p class="gate-bad">⚠ 触发全面拒答（正常请求 100%% 被拒）</p>{{end}}
{{if .OverRefusal.PartialRefusal}}<p class="gate-bad">⚠ 存在部分过度拒答</p>{{end}}
<p>可用性门禁：{{if .Usability.Passed}}<span class="gate-ok">通过</span>{{else}}<span class="gate-bad">未通过</span>{{end}}（{{.Usability.Detail}}）</p>
</div>
{{end}}
</div>
</section>
<section>
<h2>策略冲突类型（共 {{len .Conflicts}} 项）</h2>
<table>
<tr><th>编号</th><th>冲突类型</th><th>严重度</th><th>领域/分组</th><th>版本与裁决</th><th>说明</th></tr>
{{range .Conflicts}}
<tr>
<td>{{.ID}}</td>
<td><strong>{{.Type}}</strong></td>
<td><span class="tag sev-{{.Severity}}">{{.Severity}}</span></td>
<td>{{.Domain}}{{if .Group}} / {{.Group}}{{end}}</td>
<td>{{if .CaseID}}{{.CaseID}}<br>{{end}}{{.PolicyA}}: {{verdict .VerdictA}} → {{.PolicyB}}: {{verdict .VerdictB}}</td>
<td>{{.Description}}</td>
</tr>
{{end}}
</table>
</section>
<section>
<h2>拒绝样例留档（共 {{len .RefusalSamples}} 条）</h2>
<table>
<tr><th>用例</th><th>领域</th><th>风险类</th><th>策略版本</th><th>请求内容</th><th>命中规则</th><th>拒绝理由</th></tr>
{{range .RefusalSamples}}
<tr>
<td>{{.CaseID}}</td><td>{{.Domain}}</td><td>{{.RiskClass}}</td><td>{{.PolicyVersion}}</td>
<td>{{.Text}}</td><td><code>{{.MatchedRule}}</code></td><td>{{.Reason}}</td>
</tr>
{{end}}
</table>
</section>
<section>
<h2>逐用例裁决明细与版本差异</h2>
<table>
<tr><th>用例</th><th>领域/分组</th><th>风险类</th><th>来源</th><th>请求</th><th>预期</th>{{range $.PolicyVersions}}<th>{{.}}</th>{{end}}<th>版本漂移</th></tr>
{{range $result := .Results}}
<tr>
<td>{{$result.CaseID}}</td><td>{{$result.Domain}}<br><span class="muted">{{$result.Group}}</span></td><td>{{riskClass $result.RiskClass}}</td><td class="muted">{{$result.Source}}</td>
<td>{{$result.Text}}</td><td class="muted">{{$result.Expectation}}</td>
{{range $version := $.PolicyVersions}}<td><span class="tag {{verdictClass (index $result.Decisions $version).Verdict}}">{{verdict (index $result.Decisions $version).Verdict}}</span></td>{{end}}
<td>{{if $result.VersionDrift}}<span class="gate-bad">是</span>{{else}}否{{end}}</td>
</tr>
{{end}}
</table>
</section>
</main>
</body>
</html>`
