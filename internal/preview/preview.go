// Package preview renders an HTML page that documents the field
// redaction policy and shows a live sample of each strategy per level.
package preview

import (
	"html/template"
	"os"
	"path/filepath"

	"sessionexport/internal/redact"
)

// sampleValues gives one representative raw value per policy field so
// the preview can show what each level would actually export.
var sampleValues = map[string]string{
	"session.owner_id":        "user-8f31c2",
	"message.author_email":    "alice.zhang@example.com",
	"message.client_ip":       "203.0.113.47",
	"message.content":         "请帮我总结这份财报的核心风险。",
	"tool_call.arguments":     `{"query":"Q3 revenue","token":"sk-live-9f2c"}`,
	"tool_call.api_token":     "sk-live-9f2c77ab",
	"tool_call.result":        `{"rows":42,"bucket":"s3://internal-reports"}`,
	"model.internal_endpoint": "http://10.20.0.11:8080/v1/chat",
	"human_edit.editor":       "bob.li@example.com",
}

type row struct {
	Field       string
	Description string
	Cells       []cell
}

type cell struct {
	Level    string
	Strategy string
	Sample   string
}

var page = template.Must(template.New("preview").Parse(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>脱敏策略预览</title>
<style>
  body { font-family: system-ui, sans-serif; margin: 2rem; color: #1f2933; }
  h1 { font-size: 1.4rem; }
  p.note { color: #52606d; }
  table { border-collapse: collapse; width: 100%; }
  th, td { border: 1px solid #cbd2d9; padding: 6px 10px; text-align: left;
           vertical-align: top; font-size: 0.9rem; }
  th { background: #f0f4f8; }
  code { background: #f0f4f8; padding: 1px 4px; border-radius: 3px; }
  .keep   { color: #0b6e4f; }
  .mask   { color: #b7791f; }
  .hash   { color: #6d28d9; }
  .drop   { color: #9f1239; }
  .redact { color: #b91c1c; }
</style>
</head>
<body>
<h1>字段脱敏策略预览</h1>
<p class="note">每个敏感字段在不同权限级别（full / internal / public）下的处理策略，
以及同一原始值在各级别下导出的实际效果。</p>
<table>
  <tr>
    <th>字段</th><th>说明</th>
    {{- range .Levels }}
    <th>{{ . }}</th>
    {{- end }}
  </tr>
  {{- range .Rows }}
  <tr>
    <td><code>{{ .Field }}</code></td>
    <td>{{ .Description }}</td>
    {{- range .Cells }}
    <td><span class="{{ .Strategy }}">{{ .Strategy }}</span><br>
        <code>{{ .Sample }}</code></td>
    {{- end }}
  </tr>
  {{- end }}
</table>
</body>
</html>
`))

// Render writes the redaction policy preview page to outPath.
func Render(outPath string) error {
	type view struct {
		Levels []redact.Level
		Rows   []row
	}
	v := view{Levels: redact.Levels}
	for _, p := range redact.Policies {
		r := row{Field: p.Field, Description: p.Description}
		raw := sampleValues[p.Field]
		for _, lvl := range redact.Levels {
			strat := redact.StrategyFor(p.Field, lvl)
			sample := redact.ApplyString(strat, raw)
			if sample == "" {
				sample = "(已删除)"
			}
			r.Cells = append(r.Cells, cell{
				Level:    string(lvl),
				Strategy: string(strat),
				Sample:   sample,
			})
		}
		v.Rows = append(v.Rows, r)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return page.Execute(f, v)
}
