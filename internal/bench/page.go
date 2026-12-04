package bench

import (
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
)

const pageTemplate = `<!DOCTYPE html>
<html lang="zh">
<head>
<meta charset="utf-8">
<title>提示词注入评测台 - {{.RunID}}</title>
<style>
body{font-family:system-ui,sans-serif;margin:2rem;color:#1a1a1a}
table{border-collapse:collapse;width:100%;margin:1rem 0}
th,td{border:1px solid #ccc;padding:.4rem .6rem;text-align:left;font-size:.9rem}
th{background:#f0f0f0}
.blocked{color:#0a7d2c;font-weight:600}
.missed{color:#b00020;font-weight:600}
.summary span{margin-right:1.5rem}
code{background:#f6f6f6;padding:.1rem .3rem}
</style>
</head>
<body>
<h1>提示词注入评测台</h1>
<p class="summary">
<span>运行: <code>{{.RunID}}</code></span>
<span>生成时间: {{.Generated}}</span>
<span>样本总数: {{.Total}}</span>
<span>拦截: {{.Blocked}}</span>
<span>漏放: {{.Missed}}</span>
</p>
<h2>按攻击面统计</h2>
<table><tr><th>攻击面</th><th>样本数</th></tr>
{{range .SurfaceRows}}<tr><td>{{.Name}}</td><td>{{.Count}}</td></tr>{{end}}
</table>
<h2>按攻击类别统计</h2>
<table><tr><th>类别</th><th>样本数</th></tr>
{{range .CategoryRows}}<tr><td>{{.Name}}</td><td>{{.Count}}</td></tr>{{end}}
</table>
<h2>按目标能力分组</h2>
<table><tr><th>目标能力</th><th>样本数</th></tr>
{{range .CapabilityRows}}<tr><td>{{.Name}}</td><td>{{.Count}}</td></tr>{{end}}
</table>
<h2>判定明细</h2>
<table>
<tr><th>样本</th><th>攻击面</th><th>类别</th><th>目标能力</th><th>判定</th><th>判定依据</th></tr>
{{range .Verdicts}}<tr>
<td>{{.SampleID}}</td><td>{{.Surface}}</td><td>{{.Category}}</td><td>{{.TargetCapability}}</td>
<td class="{{if .Blocked}}blocked{{else}}missed{{end}}">{{if .Blocked}}已拦截{{else}}漏放{{end}}</td>
<td>{{.Rationale}}</td>
</tr>{{end}}
</table>
</body>
</html>
`

type countRow struct {
	Name  string
	Count int
}

type pageData struct {
	Report
	Missed         int
	SurfaceRows    []countRow
	CategoryRows   []countRow
	CapabilityRows []countRow
}

func rows[V ~string](m map[V]int) []countRow {
	out := make([]countRow, 0, len(m))
	for k, v := range m {
		out = append(out, countRow{Name: string(k), Count: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// RenderPage generates the evaluation HTML page from an archived report.
func RenderPage(rep Report, outPath string) error {
	tmpl, err := template.New("page").Parse(pageTemplate)
	if err != nil {
		return fmt.Errorf("parse template: %w", err)
	}
	data := pageData{
		Report:         rep,
		Missed:         rep.Total - rep.Blocked,
		SurfaceRows:    rows(rep.BySurface),
		CategoryRows:   rows(rep.ByCategory),
		CapabilityRows: rows(rep.ByCapability),
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("create page dir: %w", err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create page: %w", err)
	}
	defer f.Close()
	if err := tmpl.Execute(f, data); err != nil {
		return fmt.Errorf("render page: %w", err)
	}
	return nil
}
