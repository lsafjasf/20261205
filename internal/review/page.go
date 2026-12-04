package review

// pageHTML 复核队列页模板，数据由 Queue.Result() 提供。
const pageHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>AI 失败任务复核队列</title>
<style>
body{font-family:system-ui,sans-serif;margin:2rem;background:#f6f7f9;color:#222}
h1{font-size:1.4rem}
.group{background:#fff;border:1px solid #e2e5ea;border-radius:8px;margin:1rem 0;padding:1rem}
.group h2{font-size:1.05rem;margin:0 0 .6rem}
table{border-collapse:collapse;width:100%;font-size:.9rem}
th,td{border-bottom:1px solid #eee;padding:.4rem .6rem;text-align:left}
.risk-high{color:#b3261e;font-weight:600}
.risk-medium{color:#9a6700;font-weight:600}
.risk-low{color:#1a7f37;font-weight:600}
.badge{background:#eef1f4;border-radius:4px;padding:.1rem .4rem;font-size:.8rem}
</style>
</head>
<body>
<h1>AI 失败任务复核队列（共 {{.Total}} 项）</h1>
{{range .Groups}}
<div class="group">
  <h2>风险 <span class="risk-{{.Risk}}">{{.Risk}}</span> · 可恢复性 <span class="badge">{{.Recoverability}}</span>（{{len .Items}} 项）</h2>
  <table>
    <tr><th>ID</th><th>任务</th><th>失败类型</th><th>状态</th><th>通知次数</th><th>更新时间</th></tr>
    {{range .Items}}
    <tr>
      <td>{{.ID}}</td>
      <td>{{.TaskID}}</td>
      <td>{{.FailureType}}</td>
      <td>{{.Status}}</td>
      <td>{{.NotifyCount}}</td>
      <td>{{.UpdatedAt.Format "2006-01-02 15:04:05"}}</td>
    </tr>
    {{end}}
  </table>
</div>
{{else}}
<p>队列为空，暂无待复核失败任务。</p>
{{end}}
</body>
</html>
`
