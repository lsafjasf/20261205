package main

// analysisPage 误报分析页模板：三类分组展示，支持补充上下文与复核。
const analysisPage = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>内容审核误报分析</title>
<style>
body{font-family:system-ui,sans-serif;margin:2rem;color:#222}
h1{font-size:1.4rem}h2{font-size:1.1rem;margin-top:2rem}
table{border-collapse:collapse;width:100%;margin-top:.5rem}
th,td{border:1px solid #ddd;padding:.4rem .6rem;text-align:left;font-size:.9rem;vertical-align:top}
th{background:#f5f5f5}
.tag{display:inline-block;padding:.1rem .4rem;border-radius:4px;font-size:.8rem}
.real{background:#fde2e2}.mis{background:#e2f0fd}.conflict{background:#fff3cd}
.pending{color:#b58900}.reviewed{color:#268bd2}.confirmed{color:#dc322f}
form{margin:.3rem 0}input,select,textarea{font-size:.85rem;padding:.2rem;margin:.1rem}
button{font-size:.85rem;padding:.2rem .6rem;cursor:pointer}
small{color:#777}
</style>
</head>
<body>
<h1>内容审核误报分析</h1>
<p><small>补充上下文仅作记录，不会直接恢复内容；复核通过后自动更新规则或例外。</small></p>

{{define "caseTable"}}
<table>
<tr><th>工单</th><th>内容</th><th>模型判定</th><th>分析结论</th><th>状态</th><th>补充上下文</th><th>复核</th></tr>
{{range .}}
<tr>
<td>{{.ID}}<br><small>{{.Sample.ContentID}}</small></td>
<td>{{.Sample.Text}}<br><small>命中规则：{{range .Sample.HitRules}}{{.}} {{end}}</small></td>
<td>{{.Sample.Predicted}} ({{.Sample.Confidence}})</td>
<td>{{.Reason}}</td>
<td class="{{.Status}}">{{statusName .Status}}</td>
<td>
{{range .Contexts}}<div><b>{{.Author}}:</b> {{.Text}}</div>{{end}}
<form onsubmit="return addContext('{{.ID}}',this)">
<input name="author" placeholder="署名" required>
<input name="text" placeholder="补充上下文" required>
<button>提交</button>
</form>
</td>
<td>
{{range .Reviews}}<div><b>{{.Reviewer}}</b> {{if .Approved}}通过{{else}}驳回{{end}}：{{.Note}}</div>{{end}}
<form onsubmit="return review('{{.ID}}',this)">
<input name="reviewer" placeholder="复核人" required>
<select name="category">
<option value="real_violation">真实违规</option>
<option value="context_misunderstanding">上下文误解</option>
<option value="rule_conflict">规则冲突</option>
</select>
<select name="approved"><option value="true">通过</option><option value="false">驳回</option></select>
<input name="note" placeholder="备注">
<button>复核</button>
</form>
</td>
</tr>
{{end}}
</table>
{{end}}

<h2><span class="tag real">真实违规</span></h2>
{{template "caseTable" .RealViolations}}
<h2><span class="tag mis">上下文误解</span></h2>
{{template "caseTable" .Misunderstandings}}
<h2><span class="tag conflict">规则冲突</span></h2>
{{template "caseTable" .RuleConflicts}}

<h2>当前规则与例外</h2>
<table>
<tr><th>规则</th><th>名称</th><th>动作</th><th>启用</th></tr>
{{range .Rules}}<tr><td>{{.ID}}</td><td>{{.Name}}</td><td>{{.Action}}</td><td>{{.Enabled}}</td></tr>{{end}}
</table>
<table>
<tr><th>例外规则</th><th>内容</th><th>原因</th></tr>
{{range .Exceptions}}<tr><td>{{.RuleID}}</td><td>{{.ContentID}}</td><td>{{.Reason}}</td></tr>{{end}}
</table>

<script>
async function post(url, body){
  const r = await fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
  const j = await r.json();
  alert(j.message || j.error);
  if(r.ok) location.reload();
}
function addContext(id,f){
  post('/api/cases/'+id+'/context',{author:f.author.value,text:f.text.value});
  return false;
}
function review(id,f){
  post('/api/cases/'+id+'/review',{reviewer:f.reviewer.value,category:f.category.value,approved:f.approved.value==='true',note:f.note.value});
  return false;
}
</script>
</body>
</html>`
