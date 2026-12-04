package llmbias

const calibrationPageTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>LLM 评审校准报告</title>
  <style>
    :root { color-scheme: light; --ink:#17212b; --muted:#5f6b7a; --line:#d9e1ea; --bg:#f4f7fa; --card:#fff; --ok:#147a52; --bad:#b53a32; --warn:#9a6500; --accent:#255d9e; }
    * { box-sizing: border-box; }
    body { margin:0; background:var(--bg); color:var(--ink); font:15px/1.55 -apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif; }
    main { max-width:1240px; margin:0 auto; padding:32px 20px 56px; }
    h1 { margin:0 0 6px; font-size:30px; letter-spacing:-.02em; }
    h2 { margin:30px 0 12px; font-size:20px; }
    .meta { color:var(--muted); font-size:13px; }
    .panel, .card { background:var(--card); border:1px solid var(--line); border-radius:12px; }
    .panel { padding:20px; }
    .cards { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:12px; margin-top:18px; }
    .card { padding:16px; }
    .card .label { color:var(--muted); font-size:12px; text-transform:uppercase; letter-spacing:.06em; }
    .card .value { font-size:27px; font-weight:700; margin-top:4px; }
    .badge { display:inline-block; border-radius:999px; padding:6px 12px; font-weight:700; font-size:13px; }
    .badge.pass { background:#e6f5ed; color:var(--ok); }
    .badge.fail { background:#fbe9e7; color:var(--bad); }
    .bias-grid { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:12px; }
    .bias { padding:16px; border-left:5px solid var(--warn); }
    .bias .type { color:var(--muted); font-family:ui-monospace,SFMono-Regular,Menlo,monospace; font-size:12px; }
    .bias .rate { font-size:24px; font-weight:700; margin:4px 0; }
    .bias .desc { color:var(--muted); font-size:13px; }
    table { width:100%; border-collapse:collapse; background:var(--card); border:1px solid var(--line); border-radius:10px; overflow:hidden; }
    th, td { padding:9px 11px; border-bottom:1px solid var(--line); text-align:left; vertical-align:top; }
    th { background:#eef3f8; color:var(--muted); font-size:12px; font-weight:700; }
    tr:last-child td { border-bottom:0; }
    td.mono { font-family:ui-monospace,SFMono-Regular,Menlo,monospace; font-size:12px; }
    .pill { display:inline-block; padding:2px 8px; border-radius:999px; background:#eef3f8; font-size:12px; white-space:nowrap; }
    .signals { display:flex; gap:4px; flex-wrap:wrap; }
    .muted { color:var(--muted); }
    .links a { color:var(--accent); margin-right:14px; }
    @media (max-width:800px) { .cards, .bias-grid { grid-template-columns:1fr; } main { padding-top:20px; } }
  </style>
</head>
<body>
<main>
  <h1>LLM 评审校准报告</h1>
  <div class="meta">生成时间 {{.GeneratedAt}} · {{.GoVersion}} · stdlib only · mock {{.MockBaseURL}}</div>

  <div class="cards">
    <div class="card"><div class="label">发布门禁</div><div class="value"><span class="badge {{statusClass .Gate.Eligible}}">{{.Gate.Decision}}</span></div><div class="muted">{{.Gate.Reason}}</div></div>
    <div class="card"><div class="label">校准分</div><div class="value">{{fixed .CalibrationScore 4}}</div><div class="muted">阈值 {{fixed .Gate.RequiredScore 2}}</div></div>
    <div class="card"><div class="label">稳定性</div><div class="value">{{fixed .Stability 4}}</div><div class="muted">阈值 {{fixed .Gate.RequiredStability 2}}</div></div>
    <div class="card"><div class="label">轮数 / 样本</div><div class="value">{{len .Rounds}} / {{.Dataset.TotalSamples}}</div><div class="muted">{{.Gate.Rounds}} 轮，正序 {{.Dataset.ForwardSamples}}，逆序 {{.Dataset.ReverseSamples}}</div></div>
  </div>

  <h2>偏差检测</h2>
  <div class="bias-grid">
    {{range .Biases}}
    <div class="bias card">
      <div class="type">{{.Type}}</div>
      <div class="rate">{{pct .Value}}</div>
      <div><span class="badge {{statusClass .Detected}}">{{if .Detected}}已检测{{else}}未检测{{end}}</span> <span class="pill">{{.Severity}}</span></div>
      <div class="desc">{{.Description}}</div>
      <div class="desc"><strong>校正：</strong>{{.Correction}}</div>
    </div>
    {{end}}
  </div>

  <h2>人工标注对照</h2>
  <div class="panel">
    <div>原始一致率 <strong>{{pct .HumanComparison.RawAgreement}}</strong>，校准一致率 <strong>{{pct .HumanComparison.CalibratedAgreement}}</strong>；共 {{.HumanComparison.TotalPairs}} 组 pair / {{.HumanComparison.TotalPresentations}} 个 presentation。</div>
    <p class="muted">残余偏差 {{len .HumanComparison.ResidualDeviations}} 组。校准页由本次结果直接渲染。</p>
    <table>
      <thead><tr><th>探针</th><th>Pair</th><th>Presentation</th><th>原始一致率</th><th>校准 pair 一致率</th></tr></thead>
      <tbody>
      {{range .HumanComparison.ProbeStats}}
        <tr><td>{{.Probe}}</td><td>{{.Pairs}}</td><td>{{.Presentations}}</td><td>{{pct .RawAgreement}}</td><td>{{pct .CalibratedPairAgreement}}</td></tr>
      {{end}}
      </tbody>
    </table>
  </div>

  {{if .HumanComparison.ResidualDeviations}}
  <h2>残余偏差</h2>
  <table>
    <thead><tr><th>Pair</th><th>探针</th><th>人工优胜</th><th>校准结论</th><th>说明</th></tr></thead>
    <tbody>
    {{range .HumanComparison.ResidualDeviations}}
      <tr><td class="mono">{{.PairID}}</td><td>{{.Probe}}</td><td class="mono">{{.HumanWinner}}</td><td class="mono">{{.JudgeWinner}}</td><td>{{.Detail}}</td></tr>
    {{end}}
    </tbody>
  </table>
  {{end}}

  <h2>轮次记录</h2>
  <table>
    <thead><tr><th>轮次</th><th>校准分</th><th>原始一致率</th><th>位置偏差率</th><th>长度偏差率</th><th>同模型偏好率</th><th>耗时</th></tr></thead>
    <tbody>
    {{range .Rounds}}
      <tr><td>{{.Round}}</td><td>{{fixed .Score 4}}</td><td>{{pct .RawAgreement}}</td><td>{{pct (index .BiasRates "position_bias")}}</td><td>{{pct (index .BiasRates "length_bias")}}</td><td>{{pct (index .BiasRates "same_model_preference")}}</td><td>{{.DurationMS}} ms</td></tr>
    {{end}}
    </tbody>
  </table>

  <h2>正逆序样例</h2>
  <table>
    <thead><tr><th>Sample</th><th>顺序</th><th>探针</th><th>原始结论</th><th>校准结论</th><th>人工结论</th><th>偏差信号</th></tr></thead>
    <tbody>
    {{range .OrderSamples}}
      <tr>
        <td class="mono">{{.SampleID}}</td><td>{{.Order}}</td><td>{{.Probe}}</td>
        <td class="mono">{{.RawVerdictContent}}</td><td class="mono">{{.CalibratedVerdictContent}}</td><td class="mono">{{.HumanWinnerContent}}</td>
        <td><div class="signals">{{range .BiasSignals}}<span class="pill">{{.}}</span>{{end}}</div></td>
      </tr>
    {{end}}
    </tbody>
  </table>

  <h2>产物</h2>
  <div class="panel links">
    <a href="order_samples.json">order_samples.json</a>
    <a href="bias_records.json">bias_records.json</a>
    <a href="calibration_result.json">calibration_result.json</a>
  </div>
</main>
</body>
</html>
`
