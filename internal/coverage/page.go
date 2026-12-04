package coverage

import (
	"bytes"
	"encoding/json"
	"html/template"

	"review-sampler/internal/model"
)

const dataIslandID = "coverage-data"

var pageTmpl = template.Must(template.New("coverage").Funcs(pageFuncs).Parse(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>人工复核采样覆盖页</title>
<style>
body { font-family: sans-serif; margin: 2rem; color: #222; }
h1 { font-size: 1.4rem; }
table { border-collapse: collapse; margin: 1rem 0; }
th, td { border: 1px solid #999; padding: 0.4rem 0.8rem; font-size: 0.9rem; }
th { background: #f0f0f0; }
.gap-missing { color: #b00020; font-weight: bold; }
.gap-partial { color: #b36b00; font-weight: bold; }
.meta { color: #555; font-size: 0.9rem; }
</style>
</head>
<body>
<h1>人工复核采样覆盖页</h1>
<p class="meta">生成时间：{{.GeneratedAt}} ｜ 随机种子：{{.Seed}} ｜ 目标采样比例：{{pct .TargetRatio}}</p>
<p>去重后候选 {{.AfterMergeCount}} 条（原始 {{.CandidateCount}} 条），
实际抽中 {{.SampledCount}} 条，整体采样比例 <strong>{{pct .OverallRatio}}</strong>。</p>
<p>失败案例覆盖 {{.FailureSampled}}/{{.FailureTotal}}（{{pct .FailureRatio}}），
成功案例覆盖 {{.SuccessSampled}}/{{.SuccessTotal}}（{{pct .SuccessRatio}}）。</p>

<h2>分层覆盖</h2>
<table>
<tr><th>失败类型</th><th>模型版本</th><th>风险等级</th><th>层内总数</th><th>抽中</th><th>采样比例</th></tr>
{{range .Strata}}
<tr><td>{{.FailureType}}</td><td>{{.Model}}</td><td>{{.RiskLevel}}</td>
<td>{{.Total}}</td><td>{{.Sampled}}</td><td>{{pct .Ratio}}</td></tr>
{{end}}
</table>

<h2>覆盖缺口（{{gapCount .Gaps}}）</h2>
{{if .Gaps}}
<table>
<tr><th>失败类型</th><th>模型版本</th><th>风险等级</th><th>类型</th><th>覆盖</th><th>说明</th></tr>
{{range .Gaps}}
<tr>
<td>{{.FailureType}}</td><td>{{.Model}}</td><td>{{.RiskLevel}}</td>
<td class="{{gapClass .Kind}}">{{.Kind}}</td>
<td>{{.Sampled}}/{{.Total}}（{{pct .Coverage}}）</td><td>{{.Detail}}</td>
</tr>
{{end}}
</table>
{{else}}
<p>无覆盖缺口。</p>
{{end}}

<h2>重复样本合并（{{len .Merges}}）</h2>
{{if .Merges}}
<table>
<tr><th>保留样本</th><th>合并数量</th><th>被合并 ID</th></tr>
{{range .Merges}}
<tr><td>{{.KeptID}}</td><td>{{.Count}}</td>
<td>{{join .DroppedIDs ", "}}</td></tr>
{{end}}
</table>
{{else}}
<p>无重复样本。</p>
{{end}}

<script type="application/json" id="{{.IslandID}}">
{{.JSONIsland}}
</script>
</body>
</html>
`))

type pageData struct {
	model.Report
	IslandID   string
	JSONIsland template.JS
}

// RenderHTML 生成可读覆盖页，报告 JSON 内嵌在 script 数据岛中。
func RenderHTML(report model.Report) ([]byte, error) {
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, pageData{
		Report:     report,
		IslandID:   dataIslandID,
		JSONIsland: template.JS(raw),
	}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var pageFuncs = template.FuncMap{
	"pct": formatPercent,
	"join": func(ss []string, sep string) string {
		out := ""
		for i, s := range ss {
			if i > 0 {
				out += sep
			}
			out += s
		}
		return out
	},
	"gapCount": func(gs []model.Gap) int { return len(gs) },
	"gapClass": func(kind string) string {
		if kind == "missing_stratum" {
			return "gap-missing"
		}
		return "gap-partial"
	},
}
