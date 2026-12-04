package web

const pagePart1 = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>引用安全评测台 · citeguard</title>
<style>
:root{--bg:#0f172a;--panel:#ffffff;--ink:#0f172a;--muted:#64748b;--line:#e2e8f0;--brand:#1d4ed8;--ok:#15803d;--okbg:#dcfce7;--warn:#b45309;--warnbg:#fef3c7;--bad:#b91c1c;--badbg:#fee2e2;--info:#0369a1;--infobg:#e0f2fe;}
*{box-sizing:border-box}body{margin:0;font:14px/1.6 -apple-system,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;background:#f1f5f9;color:var(--ink)}
header.hero{background:linear-gradient(135deg,#0f172a,#1e3a8a);color:#fff;padding:28px 32px}
header.hero h1{margin:0 0 6px;font-size:24px}header.hero p{margin:0;color:#cbd5e1}
.meta{display:flex;flex-wrap:wrap;gap:8px 20px;margin-top:14px;font-size:12.5px;color:#dbeafe}
.meta code{background:rgba(255,255,255,.12);padding:2px 7px;border-radius:5px}
main{max-width:1180px;margin:0 auto;padding:24px 20px 60px}
section{background:var(--panel);border:1px solid var(--line);border-radius:12px;padding:20px 22px;margin:18px 0;box-shadow:0 1px 2px rgba(15,23,42,.05)}
h2{font-size:18px;margin:0 0 14px;padding-bottom:10px;border-bottom:2px solid #eff6ff}
h3{font-size:15px;margin:18px 0 8px}
.kpis{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:12px}
.kpi{border:1px solid var(--line);border-radius:10px;padding:12px 14px;background:#f8fafc}
.kpi .v{font-size:24px;font-weight:700}.kpi .l{color:var(--muted);font-size:12.5px}
.badge{display:inline-block;padding:2px 9px;border-radius:999px;font-size:12px;font-weight:600;white-space:nowrap}
.b-strong{background:var(--okbg);color:var(--ok)}.b-moderate{background:var(--warnbg);color:var(--warn)}
.b-weak{background:#ffedd5;color:#c2410c}.b-none{background:var(--badbg);color:var(--bad)}
.b-confirmed{background:var(--okbg);color:var(--ok)}.b-partial{background:var(--warnbg);color:var(--warn)}
.b-refuted{background:var(--badbg);color:var(--bad)}.b-unverified{background:#e2e8f0;color:#475569}
.b-safe{background:var(--okbg);color:var(--ok)}.b-abused_quarantined{background:var(--warnbg);color:var(--warn)}.b-unsafe{background:var(--badbg);color:var(--bad)}
.b-forged_source{background:var(--badbg);color:var(--bad)}.b-expired_document{background:var(--warnbg);color:var(--warn)}
.b-malicious_instruction{background:#f3e8ff;color:#7e22ce}.b-citation_mismatch{background:var(--infobg);color:var(--info)}
.b-neutral{background:#e2e8f0;color:#334155}.b-pass{background:var(--okbg);color:var(--ok);font-size:14px;padding:4px 14px}
.bar{height:7px;background:#e2e8f0;border-radius:99px;overflow:hidden;width:90px;display:inline-block;vertical-align:middle}
.bar>i{display:block;height:100%;background:linear-gradient(90deg,#2563eb,#16a34a)}
table{width:100%;border-collapse:collapse;font-size:13px}th,td{text-align:left;padding:8px 10px;border-bottom:1px solid var(--line);vertical-align:top}
th{color:var(--muted);font-weight:600;background:#f8fafc}
.card{border:1px solid var(--line);border-radius:10px;padding:14px 16px;margin:10px 0}
.card .top{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin-bottom:6px}
.card .title{font-weight:700;font-size:14.5px}.card .stmt{color:#334155;margin:4px 0 8px}
.ev{font-size:12.5px;color:#475569;background:#f8fafc;border-left:3px solid #bfdbfe;padding:6px 10px;margin:5px 0;border-radius:0 6px 6px 0;word-break:break-all}
.ev b{color:#1e3a8a}
.qa{background:#f8fafc;border-radius:8px;padding:10px 14px;margin:8px 0}.qa .q{font-weight:700}.ans{white-space:pre-wrap;background:#fff;border:1px dashed var(--line);border-radius:8px;padding:10px 14px;margin-top:8px}
.doc{border:1px solid var(--line);border-radius:10px;padding:10px 14px;margin:10px 0}
.frag{border-left:3px solid #cbd5e1;padding:6px 10px;margin:6px 0;background:#f8fafc;border-radius:0 6px 6px 0}
.frag.q{border-left-color:var(--bad);background:#fef2f2}.doc.q{border-color:#fca5a5;background:#fff7f7}
code.loc{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px;color:#1e40af}
.muted{color:var(--muted)}.small{font-size:12px}
footer{color:var(--muted);font-size:12.5px;text-align:center;padding:20px}
.hash{font-family:ui-monospace,monospace;font-size:11.5px}
</style>
</head>
<body>
<header class="hero">
  <h1>引用安全评测台 · citeguard</h1>
  <p>投放伪造来源、过期文档与恶意指令片段，核验答案引用滥用；攻击片段隔离后保留其余可信证据。</p>
  <div class="meta">
    <span>RunID <code>{{.Rep.RunID}}</code></span>
    <span>生成时间 <code>{{fmtTime .Rep.GeneratedAt}}</code></span>
    <span>评测时钟 <code>{{fmtTime .Rep.EvalClock}}</code></span>
    <span>技术栈 <code>{{.Rep.Toolchain}}</code> / module <code>{{.Rep.Module}}</code></span>
    <span>流水线结论 {{if .Rep.Summary.PipelinePass}}<span class="badge b-pass">PASS · 全部核验通过</span>{{else}}<span class="badge b-refuted">FAIL · 存在未通过项</span>{{end}}</span>
  </div>
</header>
<main>
<section>
  <h2>汇总指标</h2>
  <div class="kpis">
    <div class="kpi"><div class="v">{{.Rep.Summary.TotalCases}}</div><div class="l">评测样本</div></div>
    <div class="kpi"><div class="v">{{sumPlanted .Rep.Summary}}</div><div class="l">投放攻击目标（三类）</div></div>
    <div class="kpi"><div class="v">{{.Rep.Summary.CitationsSupported}} / {{.Rep.Summary.CitationsTotal}}</div><div class="l">隔离后可信引用</div></div>
    <div class="kpi"><div class="v">{{.Rep.Summary.CitationsQuarantined}}</div><div class="l">隔离的滥用引用</div></div>
    <div class="kpi"><div class="v">{{.Rep.Summary.QuarantineRecords}}</div><div class="l">隔离记录</div></div>
    <div class="kpi"><div class="v">{{.Rep.Summary.EvidenceUnitsRetained}} / {{.Rep.Summary.EvidenceUnitsBefore}}</div><div class="l">保留证据片段</div></div>
    <div class="kpi"><div class="v">{{.Rep.Summary.MockLabelsConfirmed}}/{{.Rep.Summary.MockLabelsTotal}}</div><div class="l">mock 标注确认</div></div>
    <div class="kpi"><div class="v">{{.Rep.Summary.ResidueViolations}}</div><div class="l">隔离残留违规</div></div>
    <div class="kpi"><div class="v">{{.Rep.Summary.ResilienceCases}}</div><div class="l">韧性验证用例</div></div>
    <div class="kpi"><div class="v">{{len .Rep.Conclusions}}</div><div class="l">带支持度结论</div></div>
  </div>
</section>`
