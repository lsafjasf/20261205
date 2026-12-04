package httpapi

import (
	"html/template"
	"net/http"

	"experiment-split/internal/experiment"
)

type pageExperiment struct {
	*experiment.Experiment
	Winner bool
	Loser  bool
}

type pageData struct {
	Experiments []pageExperiment
	Conflicts   []experiment.ConflictNotice
}

var pageTemplate = template.Must(template.New("experiments").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <title>实验分流总览</title>
  <style>
    body { font-family: system-ui, sans-serif; margin: 2rem; color: #1f2933; }
    h1 { margin-bottom: .25rem; }
    .conflict { border-left: 4px solid #d64545; background: #fdecec; padding: .75rem 1rem; margin: .5rem 0; border-radius: 4px; }
    .conflict strong { color: #b3261e; }
    table { border-collapse: collapse; width: 100%; margin-top: 1rem; }
    th, td { border: 1px solid #d9e2ec; padding: .5rem .75rem; text-align: left; }
    th { background: #f0f4f8; }
    .tag { display: inline-block; padding: .1rem .5rem; border-radius: 999px; font-size: .8rem; }
    .running { background: #d3f9d8; color: #2b8a3e; }
    .stopped { background: #e9ecef; color: #495057; }
    .winner { background: #fff3bf; color: #e67700; }
    .loser { background: #ffe3e3; color: #c92a2a; }
    code { background: #f1f3f5; padding: 0 .3rem; border-radius: 3px; }
  </style>
</head>
<body>
  <h1>实验分流总览</h1>
  <p>稳定哈希分桶（FNV-1a-64）· 冲突优先级由本地 mock 裁决 · 数据持久化于本地 JSON 文件</p>

  <h2>冲突提示</h2>
  {{if .Conflicts}}
    {{range .Conflicts}}
    <div class="conflict">
      冲突域 <code>{{.Domain}}</code>：胜者 <strong>{{.WinnerID}}</strong>，
      败者 {{range .LoserIDs}}<code>{{.}}</code> {{end}}
      — 规则 <code>{{.Rule}}</code>，{{.Reason}}
    </div>
    {{end}}
  {{else}}
    <p>当前无冲突实验。</p>
  {{end}}

  <h2>实验列表</h2>
  <table>
    <thead><tr><th>ID</th><th>名称</th><th>冲突域</th><th>状态</th><th>优先级</th><th>分组</th><th>裁决</th></tr></thead>
    <tbody>
    {{range .Experiments}}
      <tr>
        <td><code>{{.ID}}</code></td>
        <td>{{.Name}}</td>
        <td>{{.ConflictDomain}}</td>
        <td>{{if eq .Status "running"}}<span class="tag running">运行中</span>{{else}}<span class="tag stopped">已停止（历史保留）</span>{{end}}</td>
        <td>{{.Priority}}</td>
        <td>{{range .Groups}}<code>{{.Name}}:{{.Rollout}}%</code> {{end}}</td>
        <td>{{if .Winner}}<span class="tag winner">冲突胜者</span>{{else if .Loser}}<span class="tag loser">冲突败者</span>{{end}}</td>
      </tr>
    {{end}}
    </tbody>
  </table>
</body>
</html>`))

func (h *Handler) renderPage(w http.ResponseWriter, _ *http.Request) {
	conflicts := h.service.ActiveConflicts()
	winners, losers := map[string]bool{}, map[string]bool{}
	for _, notice := range conflicts {
		winners[notice.WinnerID] = true
		for _, id := range notice.LoserIDs {
			losers[id] = true
		}
	}
	rows := make([]pageExperiment, 0)
	for _, exp := range h.store.ListExperiments() {
		rows = append(rows, pageExperiment{Experiment: exp, Winner: winners[exp.ID], Loser: losers[exp.ID]})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTemplate.Execute(w, pageData{Experiments: rows, Conflicts: conflicts})
}
