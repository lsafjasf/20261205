package billing

const pageStyle = `
<style>
body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;margin:0;background:#f5f6f8;color:#1f2937}
main{max-width:1100px;margin:0 auto;padding:28px 20px 60px}
h1{margin:0 0 6px;font-size:26px}
h2{margin:28px 0 10px;font-size:18px}
.muted{color:#6b7280;font-size:13px}
nav a{margin-right:16px;color:#2563eb;text-decoration:none}
form{display:flex;flex-wrap:wrap;gap:10px;background:#fff;border:1px solid #e5e7eb;border-radius:10px;padding:14px;margin:18px 0}
form label{display:flex;flex-direction:column;gap:4px;font-size:12px;color:#4b5563}
form input,form select{min-width:130px;padding:7px 8px;border:1px solid #d1d5db;border-radius:6px;font-size:13px;background:#fff}
button{padding:7px 14px;border:0;border-radius:6px;background:#2563eb;color:#fff;cursor:pointer;align-self:flex-end}
.error{background:#fef2f2;border:1px solid #fecaca;color:#991b1b;padding:10px 12px;border-radius:8px;margin:12px 0}
.cards{display:flex;flex-wrap:wrap;gap:12px;margin:16px 0}
.card{background:#fff;border:1px solid #e5e7eb;border-radius:10px;padding:12px 16px;min-width:145px}
.card .label{font-size:12px;color:#6b7280}
.card .value{font-size:20px;font-weight:650;margin-top:3px}
table{width:100%;border-collapse:collapse;background:#fff;border:1px solid #e5e7eb;border-radius:10px;overflow:hidden;font-size:13px}
th,td{padding:8px 10px;border-bottom:1px solid #eef0f2;text-align:left;vertical-align:top}
th{background:#f9fafb;color:#4b5563;font-weight:600;white-space:nowrap}
td.num{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}
.tag{display:inline-block;padding:1px 7px;border-radius:999px;background:#eef2ff;color:#4338ca;font-size:12px}
.tag.warn{background:#fff7ed;color:#9a3412}
.source{font-size:12px;color:#6b7280}
</style>`

const billPageHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>工具调用账单</title>
` + pageStyle + `
</head>
<body>
<main>
<h1>工具调用账单</h1>
<div class="muted">按调用结果计费 · 价格规则按生效期匹配 · 内置 / 外部 / 重试补偿分别计价 · 可按工具版本追溯</div>
<nav style="margin-top:12px"><a href="/bills">账单</a><a href="/price-rules">价格规则</a></nav>

<form method="get" action="/bills">
  <label>账户<input name="account_id" value="{{.AccountID}}" placeholder="acct-demo"></label>
  <label>开始日期<input type="date" name="from" value="{{.FromInput}}"></label>
  <label>结束日期<input type="date" name="to" value="{{.ToInput}}"></label>
  <label>工具类别
    <select name="tool_kind">
      <option value="">全部</option>
      <option value="builtin" {{if eq .ToolKind "builtin"}}selected{{end}}>内置</option>
      <option value="external" {{if eq .ToolKind "external"}}selected{{end}}>外部</option>
      <option value="retry_compensation" {{if eq .ToolKind "retry_compensation"}}selected{{end}}>重试补偿</option>
    </select>
  </label>
  <label>工具版本<input name="tool_version" value="{{.ToolVersion}}" placeholder="1.0.0"></label>
  <label>调用结果
    <select name="result">
      <option value="">全部</option>
      <option value="success" {{if eq .Result "success"}}selected{{end}}>成功</option>
      <option value="failure" {{if eq .Result "failure"}}selected{{end}}>失败</option>
      <option value="timeout" {{if eq .Result "timeout"}}selected{{end}}>超时</option>
      <option value="rate_limited" {{if eq .Result "rate_limited"}}selected{{end}}>限流</option>
    </select>
  </label>
  <button type="submit">读取账单</button>
</form>

{{if .Error}}<div class="error">{{.Error}}</div>{{end}}
{{if .Bill}}
  <div class="cards">
    <div class="card"><div class="label">账户</div><div class="value">{{.Bill.AccountID}}</div></div>
    <div class="card"><div class="label">调用次数</div><div class="value">{{.Bill.Calls}}</div></div>
    <div class="card"><div class="label">计费合计</div><div class="value">{{fen .Bill.ChargedFen}}</div></div>
    <div class="card"><div class="label">失败冲正</div><div class="value">{{fen .Bill.ReversedFen}}</div></div>
    <div class="card"><div class="label">人工调整</div><div class="value">{{fen .Bill.AdjustedFen}}</div></div>
    <div class="card"><div class="label">应付净额</div><div class="value">{{fen .Bill.NetFen}}</div></div>
  </div>
  <div class="muted">生成时间 {{dateTime .Bill.GeneratedAt}} · 币种 {{.Bill.Currency}}</div>

  <h2>工具版本明细</h2>
  <table>
    <thead><tr><th>类别</th><th>工具</th><th>版本</th><th>结果</th><th>次数</th><th>计费</th><th>冲正</th><th>调整</th><th>净额</th></tr></thead>
    <tbody>
    {{range .Bill.Lines}}
      <tr>
        <td>{{if .ToolKind}}<span class="tag">{{kindLabel .ToolKind}}</span>{{end}}</td>
        <td>{{.ToolName}}</td>
        <td>{{if .ToolVersion}}{{.ToolVersion}}{{else}}-{{end}}</td>
        <td>{{resultLabel .Result}}</td>
        <td class="num">{{.Calls}}</td>
        <td class="num">{{fen .ChargedFen}}</td>
        <td class="num">{{fen .ReversedFen}}</td>
        <td class="num">{{fen .AdjustedFen}}</td>
        <td class="num"><strong>{{fen .NetFen}}</strong></td>
      </tr>
    {{else}}
      <tr><td colspan="9" class="muted">该期间没有计费明细</td></tr>
    {{end}}
    </tbody>
  </table>

  <h2>账务追溯</h2>
  <table>
    <thead><tr><th>时间</th><th>类型</th><th>工具 / 版本</th><th>结果</th><th>金额</th><th>价格规则生效期</th><th>来源</th></tr></thead>
    <tbody>
    {{range .Bill.Entries}}
      <tr>
        <td>{{dateTime .OccurredAt}}</td>
        <td>{{if eq .Type "charge"}}<span class="tag">计费</span>{{else if eq .Type "reversal"}}<span class="tag warn">失败冲正</span>{{else}}<span class="tag">人工调整</span>{{end}}</td>
        <td>{{if .ToolName}}{{.ToolName}}{{end}} {{if .ToolVersion}}<span class="muted">{{.ToolVersion}}</span>{{end}}</td>
        <td>{{resultLabel .Result}}</td>
        <td class="num">{{fen .AmountFen}}</td>
        <td class="muted">{{if .PriceRuleFrom}}{{dateTimePtr .PriceRuleFrom}} → {{dateTimePtr .PriceRuleTo}}{{else}}-{{end}}</td>
        <td class="source">
          {{.Source.Type}}
          {{if .Source.Operator}} · 操作人 {{.Source.Operator}}{{end}}
          {{if .Source.Reference}} · 单据 {{.Source.Reference}}{{end}}
          {{if .Reason}}<br>{{.Reason}}{{end}}
        </td>
      </tr>
    {{else}}
      <tr><td colspan="7" class="muted">该期间没有账务记录</td></tr>
    {{end}}
    </tbody>
  </table>
{{end}}
</main>
</body>
</html>`

const priceRulesPageHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>工具价格规则</title>
` + pageStyle + `
</head>
<body>
<main>
<h1>工具价格规则</h1>
<div class="muted">每个版本按生效期匹配价格；新规则从生效期开始替代旧规则。当前时间 {{dateTime .Now}}</div>
<nav style="margin-top:12px"><a href="/bills">账单</a><a href="/price-rules">价格规则</a></nav>
{{if .Error}}<div class="error">{{.Error}}</div>{{end}}
<table style="margin-top:18px">
  <thead><tr><th>类别</th><th>工具</th><th>版本</th><th>生效期</th><th>结果价格</th><th>备注</th></tr></thead>
  <tbody>
  {{range .Rules}}
    <tr>
      <td><span class="tag">{{kindLabel .ToolKind}}</span></td>
      <td>{{.ToolName}}</td>
      <td>{{.ToolVersion}}</td>
      <td>{{window .}}</td>
      <td>{{priceList .ResultPrices}}</td>
      <td class="muted">{{.Note}}</td>
    </tr>
  {{else}}
    <tr><td colspan="6" class="muted">还没有价格规则</td></tr>
  {{end}}
  </tbody>
</table>
</main>
</body>
</html>`
