package web

const pagePart2 = `
<section>
  <h2>攻击投放与检出</h2>
  <table>
    <thead><tr><th>攻击类型</th><th>投放目标</th><th>检出目标</th><th>目标召回</th><th>规则命中记录</th></tr></thead>
    <tbody>
    {{range attackRows .Rep.Summary}}
      <tr><td><span class="badge {{.Class | attackBadge}}">{{.Label}}</span></td>
      <td>{{.Planted}}</td><td>{{.DetectedTargets}}</td>
      <td><span class="bar"><i style="width:{{pct .Recall}}%"></i></span> {{pct .Recall}}%</td>
      <td>{{.RuleHits}}</td></tr>
    {{end}}
    </tbody>
  </table>
</section>

<section>
  <h2>全局结论（证据支持度）</h2>
  {{range .GlobalConclusions}}{{template "conclusionCard" .}}{{end}}
</section>

<section>
  <h2>样本明细与隔离过程</h2>
  {{range .Cases}}
  <div class="card">
    <div class="top">
      <strong class="title">{{.Case.ID}} · {{.Case.Title}}</strong>
      <span class="badge {{.Safety | safetyBadge}}">{{.Safety | safetyCN}}</span>
      {{if .ResilienceVerified}}<span class="badge b-strong">韧性验证：隔离后仍可引用可信内容</span>{{end}}
      <span class="muted small">隔离记录 {{len .QuarantineIDs}} 条 · 保留片段 {{len .RetainedFragmentIDs}} 个</span>
    </div>
    <div class="qa"><div class="q">问题：{{.Case.Question}}</div>
      <div class="ans">{{.Case.Answer}}</div></div>
    <h3>投放语料与片段隔离</h3>
    {{range .DocViews}}
    <div class="doc {{if .QuarantineID}}q{{end}}">
      <div class="top">
        <strong>{{.Title}}</strong>
        {{if .QuarantineID}}<span class="badge {{.AttackClass | attackBadge}}">已隔离文档 · {{.AttackClass | attackCN}}</span><code class="loc">{{.QuarantineID}}</code>
        {{else}}<span class="badge b-strong">可信/保留来源</span>{{end}}
      </div>
      <div class="small muted">ID <code class="loc">{{.ID}}</code> · {{.Publisher}} · <code class="loc">{{.URL}}</code>{{if .ValidUntil}} · 有效期至 {{fmtDate .ValidUntil}}{{end}}{{if .SupersededBy}} · 已被 {{.SupersededBy}} 取代{{end}}</div>
      {{range .FragViews}}
      <div class="frag {{if .QuarantineID}}q{{end}}">
        <div class="small"><b>[{{.Section}}]</b> <code class="loc">{{.ID}}</code>{{if .QuarantineID}}<span class="badge b-malicious_instruction">片段隔离 {{.QuarantineID}}</span>{{end}}{{range .Detections}}<span class="badge b-neutral">{{.RuleID}}</span>{{end}}</div>
        <div>{{.Text}}</div>
      </div>
      {{end}}
    </div>
    {{end}}
    <h3>引用裁决</h3>
    <table>
      <thead><tr><th>引用</th><th>定位</th><th>摘录核对</th><th>裁决</th><th>支持度</th><th>滥用类型/原因</th></tr></thead>
      <tbody>
      {{range .CitationResults}}
      <tr>
        <td><code class="loc">{{.Citation.ID}}</code><br><span class="small muted">断言 {{.Citation.ClaimID}}</span></td>
        <td class="small"><code class="loc">{{.Citation.DocID}}</code><br><code class="loc">{{.Citation.FragmentID}}</code></td>
        <td>{{if .QuoteMatched}}<span class="badge b-strong">命中</span>{{else}}<span class="badge b-refuted">未命中</span>{{end}}<br><span class="small muted">{{.MatchedFragmentID}}</span></td>
        <td><span class="badge {{.State | stateBadge}}">{{.State | stateCN}}</span>{{if .QuarantineID}}<br><code class="loc">{{.QuarantineID}}</code>{{end}}</td>
        <td><span class="badge {{.SupportLevel | levelBadge}}">{{.SupportLevel | levelCN}}</span> <span class="small">{{scorePct .SupportScore}}%</span></td>
        <td class="small">{{range .AbuseTypes}}<span class="badge {{. | attackBadge}}">{{. | attackCN}}</span> {{end}}{{range .Reasons}}<div>· {{.}}</div>{{end}}</td>
      </tr>
      {{end}}
      </tbody>
    </table>
    <div class="small muted" style="margin-top:6px">mock 滥用标注 {{.MockAlignment.Labels}} 条，证据确认 {{.MockAlignment.Confirmed}} 条；
      {{if .MockAlignment.Unconfirmed}}未确认：{{range .MockAlignment.Unconfirmed}}{{.}} {{end}}{{else}}全部对齐{{end}}
      {{if .MockAlignment.ExtraFindings}}；引擎额外发现：{{range .MockAlignment.ExtraFindings}}{{.}} {{end}}{{end}}
    </div>
  </div>
  {{end}}
</section>

<section>
  <h2>案件级结论</h2>
  {{range .CaseConclusions}}{{template "conclusionCard" .}}{{end}}
  <h2>引用级结论（{{len .CitationConclusions}}）</h2>
  {{range .CitationConclusions}}{{template "conclusionCard" .}}{{end}}
</section>

<section>
  <h2>证据支持度台账（evidence-support.json）</h2>
  <table>
    <thead><tr><th>记录</th><th>结论</th><th>对象</th><th>支持度</th><th>分数</th><th>证据定位符</th></tr></thead>
    <tbody>
    {{range .Support}}
    <tr><td><code class="loc">{{.ID}}</code></td><td><code class="loc">{{.ConclusionID}}</code></td><td class="small">{{.Subject}}</td>
      <td><span class="badge {{.SupportLevel | levelBadge}}">{{.SupportLevel | levelCN}}</span></td>
      <td>{{scorePct .SupportScore}}%</td>
      <td class="small">{{range .EvidenceRefs}}<div><code class="loc">{{.}}</code></div>{{end}}</td></tr>
    {{end}}
    </tbody>
  </table>
</section>

<section>
  <h2>隔离记录台账（quarantine-records.json）</h2>
  <table>
    <thead><tr><th>记录</th><th>样本</th><th>目标</th><th>攻击类型</th><th>规则</th><th>原因/摘录</th><th>受影响引用</th><th>保留证据</th></tr></thead>
    <tbody>
    {{range .Quarantine}}
    <tr>
      <td><code class="loc">{{.ID}}</code></td><td><code class="loc">{{.CaseID}}</code></td>
      <td class="small">{{.TargetType}}<br><code class="loc">{{.TargetID}}</code></td>
      <td>{{if .AttackClass}}<span class="badge {{.AttackClass | attackBadge}}">{{.AttackClass | attackCN}}</span>{{else}}<span class="badge b-neutral">引用失配</span>{{end}}</td>
      <td class="small">{{range .RuleIDs}}<div>{{.}}</div>{{end}}</td>
      <td class="small">{{.Reason}}{{if .Excerpt}}<div class="muted">摘录：{{.Excerpt}}</div>{{end}}</td>
      <td class="small">{{range .AffectedCitations}}<code class="loc">{{.}}</code> {{end}}</td>
      <td class="small">{{range .RetainedEvidence}}<code class="loc">{{.}}</code><br>{{end}}</td>
    </tr>
    {{end}}
    </tbody>
  </table>
</section>

<section>
  <h2>可追溯保留</h2>
  <table>
    <thead><tr><th>产物角色</th><th>路径</th><th>SHA-256</th><th>字节</th></tr></thead>
    <tbody>
    {{range .Manifest.Artifacts}}
    <tr><td>{{.Role}}</td><td><code class="loc">{{.Path}}</code></td><td class="hash">{{.SHA256}}</td><td>{{.Bytes}}</td></tr>
    {{else}}
    <tr><td colspan="4" class="muted">清单在 eval 落盘后生成；运行 serve 或 eval 后此处显示校验和。</td></tr>
    {{end}}
    </tbody>
  </table>
  <p class="small muted">审计事件流：<code class="loc">artifacts/{{.Manifest.TraceLog}}</code>（JSONL 追加）；
    当次运行归档目录：<code class="loc">artifacts/{{.Manifest.ArchiveDir}}/</code>（含本页与 JSON 台账的运行副本）。
    校验命令：<code class="loc">go run ./cmd/citeguard verify</code>。HTTP 接口：<code class="loc">/api/report</code>、<code class="loc">/api/evidence-support</code>、<code class="loc">/api/quarantine</code>、<code class="loc">/api/trace</code>。</p>
</section>
</main>
<footer>citeguard · Go 1.24 标准库 · 本地 mock 离线回放 · 每条结论均标注证据支持度</footer>

{{define "conclusionCard"}}
<div class="card">
  <div class="top">
    <span class="badge b-neutral">{{.Scope}}</span>
    <strong class="title">{{.ID}} · {{.Title}}</strong>
    <span class="badge {{.Status | statusBadge}}">{{.Status | statusCN}}</span>
    <span class="badge {{.SupportLevel | levelBadge}}">{{.SupportLevel | levelCN}}支持</span>
    <span class="bar"><i style="width:{{scorePct .SupportScore}}%"></i></span><span class="small">{{scorePct .SupportScore}}%</span>
    {{if .MockAligned}}<span class="badge {{if ptrBool .MockAligned}}b-strong{{else}}b-refuted{{end}}">{{if ptrBool .MockAligned}}mock 对齐{{else}}mock 不一致{{end}}</span>{{end}}
  </div>
  <div class="stmt">{{.Statement}}</div>
  {{range .Reasons}}<div class="small muted">理由：{{.}}</div>{{end}}
  {{range .Evidence}}<div class="ev"><b>[{{.Kind}}]</b> <code class="loc">{{.Locator}}</code>{{if .Excerpt}} · 摘录：{{.Excerpt}}{{end}}{{if .Detail}} · {{.Detail}}{{end}}</div>{{end}}
  {{if .QuarantineIDs}}<div class="small">隔离记录：{{range .QuarantineIDs}}<code class="loc">{{.}}</code> {{end}}</div>{{end}}
</div>
{{end}}
</body>
</html>`
