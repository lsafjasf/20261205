package render

import (
	"html/template"
	"io"

	"policyreview/internal/review"
)

const htmlTemplate = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <title>AI 安全策略变更影响评审</title>
  <style>
    body { font-family: sans-serif; margin: 2rem; color: #1f2937; }
    h1 { font-size: 1.4rem; }
    h2 { font-size: 1.1rem; margin-top: 1.5rem; }
    table { border-collapse: collapse; width: 100%; margin-top: .5rem; }
    th, td { border: 1px solid #d1d5db; padding: .4rem .6rem; text-align: left; }
    th { background: #f3f4f6; }
    .added { color: #15803d; }
    .invalidated { color: #b91c1c; }
    .conflict { color: #b45309; }
    .pinned { background: #fef3c7; }
    code { background: #f3f4f6; padding: 0 .25rem; border-radius: 3px; }
  </style>
</head>
<body>
  <h1>AI 安全策略变更影响评审页</h1>
  <p>基线策略：<code>{{.BasePolicyID}}</code> ｜ 拟议策略：<code>{{.ProposedPolicyID}}</code></p>

  <h2 class="added">新增规则（{{len .Report.Added}}）</h2>
  {{template "ruleTable" .Report.Added}}

  <h2 class="invalidated">失效规则（{{len .Report.Invalidated}}）</h2>
  {{template "ruleTable" .Report.Invalidated}}

  <h2 class="conflict">冲突规则（{{len .Report.Conflicted}}）</h2>
  <table>
    <tr><th>资源</th><th>动作</th><th>作用域</th><th>类型</th><th>状态</th><th>涉及规则</th></tr>
    {{range .Report.Conflicted}}
    <tr>
      <td>{{.Resource}}</td>
      <td>{{.Action}}</td>
      <td>{{.Scope.Kind}}/{{.Scope.ID}}</td>
      <td>{{.Kind}}</td>
      <td>{{if .PreExisting}}既有冲突{{else}}新增冲突{{end}}</td>
      <td>{{range .Rules}}<code>{{.ID}}</code> {{end}}</td>
    </tr>
    {{end}}
  </table>

  <h2>层级影响范围</h2>
  <table>
    <tr><th>层级节点</th><th>新增</th><th>失效</th><th>效果变化</th><th>冲突</th></tr>
    {{range .Assessment.Scopes}}
    <tr>
      <td>{{.Scope.Kind}}/{{.Scope.ID}}</td>
      <td>{{len .Added}}</td>
      <td>{{len .Removed}}</td>
      <td>{{len .Changed}}</td>
      <td>{{len .Conflicts}}</td>
    </tr>
    {{end}}
  </table>

  <h2>运行中任务</h2>
  <table>
    <tr><th>任务</th><th>状态</th><th>说明</th></tr>
    {{range .Assessment.Tasks}}
    <tr class="{{if .Pinned}}pinned{{end}}">
      <td>{{.Scope.ID}}</td>
      <td>{{if .Pinned}}策略固定{{else}}未运行{{end}}</td>
      <td>{{if .Pinned}}保持启动时策略 {{.StartupPolicyID}}，重启后才采用新策略{{else}}下次启动应用新策略{{end}}</td>
    </tr>
    {{end}}
  </table>
</body>
</html>`

const ruleTableTemplate = `{{define "ruleTable"}}
<table>
  <tr><th>规则 ID</th><th>资源</th><th>动作</th><th>效果</th><th>作用域</th><th>原因</th></tr>
  {{range .}}
  <tr>
    <td><code>{{.Rule.ID}}</code></td>
    <td>{{.Rule.Resource}}</td>
    <td>{{.Rule.Action}}</td>
    <td>{{.Rule.Effect}}</td>
    <td>{{.Rule.Scope.Kind}}/{{.Rule.Scope.ID}}</td>
    <td>{{.Reason}}</td>
  </tr>
  {{end}}
</table>
{{end}}`

var pageTemplate = template.Must(
	template.New("page").Parse(ruleTableTemplate + htmlTemplate),
)

// HTML 将评审结论渲染为 HTML 评审页并写入 w。
func HTML(w io.Writer, result *review.Result) error {
	return pageTemplate.Execute(w, result)
}
