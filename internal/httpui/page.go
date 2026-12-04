package httpui

import (
	"html/template"
	"net/http"
	"time"
)

type pageBucketRow struct {
	Key         string
	TotalP95Ms  int64
	QueueMs     int64
	InferenceMs int64
	StreamMs    int64
	Samples     int
	Sufficient  bool
}

type pageData struct {
	GeneratedAt string
	Protection  sloProtectionView
	Rows        []pageBucketRow
	RecordCount int
}

type sloProtectionView struct {
	MinSamples            int
	WindowSampleLimit     int
	WindowDurationSeconds int
	AutoDegradeEnabled    bool
	CooldownSeconds       int
}

const pageTemplate = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>延迟 SLO 保护阈值页</title>
<style>
body { font-family: -apple-system, "Segoe UI", sans-serif; margin: 2rem; color: #1f2937; }
h1 { font-size: 1.4rem; }
.meta { display: flex; flex-wrap: wrap; gap: 1.5rem; background: #f3f4f6; padding: 1rem; border-radius: 8px; }
.meta div { min-width: 12rem; }
.meta b { display: block; color: #6b7280; font-size: .8rem; margin-bottom: .2rem; }
table { border-collapse: collapse; width: 100%; margin-top: 1.5rem; font-size: .9rem; }
th, td { border: 1px solid #d1d5db; padding: .5rem .75rem; text-align: right; }
th:first-child, td:first-child { text-align: left; }
th { background: #eef2ff; }
.ok { color: #047857; font-weight: 600; }
.bad { color: #b91c1c; font-weight: 600; }
.note { color: #6b7280; font-size: .85rem; margin-top: .75rem; }
</style>
</head>
<body>
<h1>模型调用延迟 SLO · 保护阈值页（只读）</h1>
<div class="meta">
  <div><b>最小样本数（不足禁止自动降级）</b>{{.Protection.MinSamples}}</div>
  <div><b>窗口样本上限</b>{{.Protection.WindowSampleLimit}}</div>
  <div><b>窗口时长（秒）</b>{{.Protection.WindowDurationSeconds}}</div>
  <div><b>自动降级开关</b>{{if .Protection.AutoDegradeEnabled}}开启{{else}}关闭{{end}}</div>
  <div><b>冷却期（秒）</b>{{.Protection.CooldownSeconds}}</div>
  <div><b>降级/抑制记录数</b>{{.RecordCount}}</div>
</div>
<table>
<thead><tr><th>功能类型 / 上下文规模</th><th>总 P95 (ms)</th><th>排队 P95</th><th>推理 P95</th><th>流式 P95</th><th>窗口样本</th><th>样本是否充足</th></tr></thead>
<tbody>
{{range .Rows}}
<tr>
  <td>{{.Key}}</td><td>{{.TotalP95Ms}}</td><td>{{.QueueMs}}</td><td>{{.InferenceMs}}</td><td>{{.StreamMs}}</td>
  <td>{{.Samples}}</td>
  <td class="{{if .Sufficient}}ok{{else}}bad{{end}}">{{if .Sufficient}}充足{{else}}不足 · 禁止自动降级{{end}}</td>
</tr>
{{end}}
</tbody>
</table>
<p class="note">页面生成时间：{{.GeneratedAt}} · JSON 接口：/api/thresholds /api/protection /api/windows /api/records</p>
</body>
</html>
`

func (s *Server) handlePage(w http.ResponseWriter, _ *http.Request) {
	now := time.Now()
	snapshot := s.collector.Snapshot(now.UnixMilli())
	rows := make([]pageBucketRow, 0, len(s.thresholds))
	for _, t := range s.thresholds {
		queue, _ := t.StageTarget("queue")
		inference, _ := t.StageTarget("inference")
		stream, _ := t.StageTarget("stream")
		count := len(snapshot[t.Key()])
		rows = append(rows, pageBucketRow{
			Key:         t.Key(),
			TotalP95Ms:  t.TotalP95Ms,
			QueueMs:     queue,
			InferenceMs: inference,
			StreamMs:    stream,
			Samples:     count,
			Sufficient:  count >= s.protection.MinSamples,
		})
	}

	data := pageData{
		GeneratedAt: now.Format(time.RFC3339),
		Protection: sloProtectionView{
			MinSamples:            s.protection.MinSamples,
			WindowSampleLimit:     s.protection.WindowSampleLimit,
			WindowDurationSeconds: s.protection.WindowDurationSeconds,
			AutoDegradeEnabled:    s.protection.AutoDegradeEnabled,
			CooldownSeconds:       s.protection.CooldownSeconds,
		},
		Rows:        rows,
		RecordCount: len(s.collector.Records()),
	}

	tmpl, err := template.New("page").Parse(pageTemplate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = tmpl.Execute(w, data)
}
