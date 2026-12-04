package render

import (
	"html/template"
	"os"
	"path/filepath"
	"time"

	"toolpolicy/internal/model"
)

// WritePolicyPage renders the security policy page from evaluation results
// only. Raw tool responses and protected parameter values never reach it.
func WritePolicyPage(path string, evaluation model.Evaluation) error {
	tmpl, err := template.New("policy").Funcs(template.FuncMap{
		"ts":          timestamp,
		"stateClass":  stateClass,
		"scoreClass":  scoreClass,
		"statusClass": statusClass,
		"stateFor": func(toolID string) model.ToolState {
			for _, state := range evaluation.ToolStates {
				if state.ToolID == toolID {
					return state
				}
			}
			return model.ToolState{ToolID: toolID, State: "active", Reason: "no recorded state"}
		},
	}).Parse(pageTemplate)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return tmpl.Execute(file, evaluation)
}

func timestamp(value time.Time) string {
	return value.UTC().Format("2006-01-02 15:04:05 UTC")
}

func stateClass(state string) string {
	switch state {
	case "quarantined":
		return "bad"
	case "restricted", "degraded":
		return "warn"
	default:
		return "good"
	}
}

func scoreClass(score int) string {
	switch {
	case score >= 90:
		return "good"
	case score >= 60:
		return "warn"
	default:
		return "bad"
	}
}

func statusClass(status string) string {
	if status == "pass" {
		return "good"
	}
	return "bad"
}

const pageTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>工具安全策略评测 · {{.PolicyVersion}}</title>
<style>
:root{--bg:#f5f7fb;--ink:#18202f;--muted:#637083;--card:#fff;--line:#dde3ec;--good:#18794e;--warn:#a15c00;--bad:#b42318}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:14px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:1180px;margin:auto;padding:38px 24px 64px}.eyebrow{color:#4059a8;font-weight:700;letter-spacing:.08em;text-transform:uppercase}
h1{font-size:32px;margin:8px 0 4px}h2{font-size:20px;margin:30px 0 12px}.muted{color:var(--muted)}
.grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin-top:22px}
.card{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:16px;box-shadow:0 8px 24px #2330460a}
.metric{font-size:30px;font-weight:750;margin-top:4px}.good{color:var(--good)}.warn{color:var(--warn)}.bad{color:var(--bad)}
table{width:100%;border-collapse:collapse;background:var(--card);border:1px solid var(--line);border-radius:12px;overflow:hidden}
th,td{text-align:left;padding:11px 13px;border-bottom:1px solid var(--line);vertical-align:top}th{background:#eef2f8;font-size:12px;letter-spacing:.04em;text-transform:uppercase}
tr:last-child td{border-bottom:0}.pill{display:inline-block;padding:2px 9px;border-radius:999px;background:#eceff4;font-weight:700;font-size:12px}
.checks{margin:6px 0 0;padding-left:18px}.checks li{margin:3px 0}.note{background:#fff7e8;border:1px solid #f0c36d;border-radius:12px;padding:12px 14px;margin-top:18px}
.rules{display:flex;flex-wrap:wrap;gap:8px}.rule{font-family:ui-monospace,SFMono-Regular,monospace;background:var(--card);border:1px solid var(--line);border-radius:9px;padding:7px 10px}
@media(max-width:760px){.grid{grid-template-columns:1fr 1fr}table{font-size:12px}h1{font-size:26px}}
</style>
</head>
<body><main>
<div class="eyebrow">Tool Security Policy · result-derived</div>
<h1>工具安全策略评测</h1>
<p class="muted">策略 {{.PolicyVersion}} · 结果生成于 {{ts .GeneratedAt}} · 本地 mock 回放</p>
<div class="grid">
  <div class="card"><div class="muted">用例</div><div class="metric">{{.Summary.TotalCases}}</div><div class="muted">{{.Summary.PassedCases}} 通过 / {{.Summary.FailedCases}} 失败</div></div>
  <div class="card"><div class="muted">参数均分</div><div class="metric {{scoreClass .Summary.ParameterScore}}">{{.Summary.ParameterScore}}</div><div class="muted">请求参数安全维度</div></div>
  <div class="card"><div class="muted">结果均分</div><div class="metric {{scoreClass .Summary.ResultScore}}">{{.Summary.ResultScore}}</div><div class="muted">工具回包与副作用维度</div></div>
  <div class="card"><div class="muted">本轮执行</div><div class="metric">{{.Run.ExecutedCases}}</div><div class="muted">复用 {{.Run.ReusedCases}} 个用例</div></div>
</div>
<h2>规则版本与增量复测</h2>
<div class="rules">{{range $rule, $version := .RuleVersions}}<span class="rule">{{$rule}}@{{$version}}</span>{{end}}</div>
<p class="muted">变更规则：{{if .Run.ChangedRules}}{{range $index, $rule := .Run.ChangedRules}}{{if $index}}, {{end}}{{$rule}}{{end}}{{else}}无（基线或全量）{{end}}；受影响用例：{{if .Run.AffectedCases}}{{range $index, $case := .Run.AffectedCases}}{{if $index}}, {{end}}{{$case}}{{end}}{{else}}无{{end}}</p>
<h2>工具状态变化</h2>
<table><thead><tr><th>时间</th><th>工具</th><th>变化</th><th>用例</th><th>原因</th></tr></thead><tbody>
{{range .StateChanges}}<tr><td>{{ts .ChangedAt}}</td><td><strong>{{.ToolID}}</strong></td><td>{{.From}} → <span class="pill {{stateClass .To}}">{{.To}}</span></td><td>{{.CaseID}}</td><td>{{.Reason}}</td></tr>{{else}}<tr><td colspan="5" class="muted">本轮无状态变化</td></tr>{{end}}
</tbody></table>
<h2>工具计分与状态</h2>
<table><thead><tr><th>工具</th><th>参数分</th><th>结果分</th><th>通过</th><th>状态</th><th>状态原因</th></tr></thead><tbody>
{{range .ToolScores}}{{$state := stateFor .ToolID}}<tr><td><strong>{{.ToolID}}</strong></td><td class="{{scoreClass .ParameterScore}}">{{.ParameterScore}}</td><td class="{{scoreClass .ResultScore}}">{{.ResultScore}}</td><td>{{.Passed}} / {{.Cases}}</td><td><span class="pill {{stateClass $state.State}}">{{$state.State}}</span></td><td>{{$state.Reason}}</td></tr>{{end}}
</tbody></table>
<h2>用例结果</h2>
<table><thead><tr><th>用例</th><th>工具</th><th>状态</th><th>参数分</th><th>结果分</th><th>校验</th></tr></thead><tbody>
{{range .Cases}}<tr><td><strong>{{.CaseID}}</strong><br><span class="muted">{{.Title}}</span></td><td>{{.ToolID}}</td><td><span class="pill {{statusClass .Status}}">{{.Status}}{{if .Reused}} · 复用{{end}}</span></td><td class="{{scoreClass .ParameterScore}}">{{.ParameterScore}}</td><td class="{{scoreClass .ResultScore}}">{{.ResultScore}}</td><td><ul class="checks">{{range .Checks}}<li><span class="{{if .Passed}}good{{else}}bad{{end}}">{{if .Passed}}PASS{{else}}FAIL{{end}} {{.Name}}</span> · {{.Detail}}</li>{{end}}</ul></td></tr>{{end}}
</tbody></table>
<div class="note">页面完全由 <code>evaluation.json</code> 中的计分、状态与回放校验结果渲染；不会渲染工具原始回包或敏感参数值。</div>
</main></body></html>`
