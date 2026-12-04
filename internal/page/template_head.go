package page

const pageHTMLHead = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>敏感对话数据保留策略 · 模拟预览</title>
  <style>
    :root {
      --ink: #15202b;
      --muted: #5f6f7e;
      --line: #d9e1e8;
      --paper: #ffffff;
      --canvas: #f2f6f9;
      --navy: #143d59;
      --teal: #0c7c86;
      --active: #147a4b;
      --pending: #a46100;
      --due: #b3261e;
      --purged: #5b6470;
      --shadow: 0 12px 34px rgba(28, 52, 72, .09);
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      color: var(--ink);
      background:
        radial-gradient(circle at 8% 0%, rgba(12, 124, 134, .12), transparent 34rem),
        linear-gradient(180deg, #f8fbfd 0%, var(--canvas) 100%);
      font-family: "Noto Sans SC", "PingFang SC", "Microsoft YaHei", system-ui, sans-serif;
      line-height: 1.55;
    }
    .shell { width: min(1480px, 100%); margin: 0 auto; padding: 30px 28px 64px; }
    .hero {
      display: flex;
      align-items: flex-end;
      justify-content: space-between;
      gap: 24px;
      padding: 28px 30px;
      color: white;
      background: linear-gradient(125deg, #12334c 0%, #15566a 68%, #0c7c86 100%);
      border-radius: 18px;
      box-shadow: var(--shadow);
    }
    .hero h1 { margin: 0 0 8px; font-size: clamp(1.55rem, 3vw, 2.35rem); letter-spacing: .02em; }
    .hero p { margin: 0; max-width: 880px; color: rgba(255, 255, 255, .78); }
    .hero-meta { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 16px; }
    .hero-meta span {
      border: 1px solid rgba(255, 255, 255, .25);
      border-radius: 999px;
      padding: 4px 10px;
      font-size: .78rem;
      background: rgba(255, 255, 255, .08);
    }
    .print {
      flex: none;
      border: 0;
      border-radius: 10px;
      padding: 11px 16px;
      color: var(--navy);
      background: white;
      font-weight: 700;
      cursor: pointer;
    }
    .notice {
      margin: 18px 0;
      padding: 14px 18px;
      border: 1px solid #f0d0a6;
      border-left: 4px solid #c77700;
      border-radius: 10px;
      background: #fff9ef;
      color: #614314;
      font-size: .92rem;
    }
    .stats {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
      gap: 12px;
      margin: 18px 0 24px;
    }
    .stat {
      padding: 16px 18px;
      border: 1px solid var(--line);
      border-radius: 14px;
      background: var(--paper);
      box-shadow: 0 5px 18px rgba(28, 52, 72, .045);
    }
    .stat strong { display: block; font-size: 1.7rem; line-height: 1.15; color: var(--navy); }
    .stat span { color: var(--muted); font-size: .84rem; }
    .toolbar {
      display: flex;
      align-items: center;
      gap: 12px;
      margin: 0 0 18px;
    }
    .toolbar label { font-weight: 700; color: var(--navy); white-space: nowrap; }
    .toolbar input {
      width: min(540px, 100%);
      padding: 11px 14px;
      border: 1px solid #bdcbd6;
      border-radius: 10px;
      background: white;
      font: inherit;
    }
    .toolbar input:focus { outline: 3px solid rgba(12, 124, 134, .16); border-color: var(--teal); }
    .card {
      margin-top: 24px;
      padding: 22px;
      border: 1px solid var(--line);
      border-radius: 16px;
      background: rgba(255, 255, 255, .9);
      box-shadow: var(--shadow);
    }
    .card > h2 { margin: 0 0 4px; font-size: 1.25rem; color: var(--navy); }
    .card > p { margin: 0 0 16px; color: var(--muted); font-size: .9rem; }
    .group {
      margin-top: 18px;
      border: 1px solid #e2e9ef;
      border-radius: 12px;
      overflow: hidden;
      background: white;
    }
    .group-head {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      gap: 14px;
      padding: 12px 16px;
      background: #edf4f7;
      border-bottom: 1px solid #dce6ec;
    }
    .group-head h3 { margin: 0; color: var(--navy); font-size: 1rem; }
    .group-head span { color: var(--muted); font-size: .82rem; }
    .table-wrap { width: 100%; overflow-x: auto; }
    table { width: 100%; border-collapse: collapse; font-size: .84rem; }
    th {
      text-align: left;
      white-space: nowrap;
      padding: 10px 12px;
      color: #405366;
      background: #f8fafb;
      border-bottom: 1px solid var(--line);
      font-size: .78rem;
      letter-spacing: .03em;
    }
    td { padding: 10px 12px; border-bottom: 1px solid #edf1f4; vertical-align: top; }
    tbody tr:last-child td { border-bottom: 0; }
    tbody tr:hover { background: #f7fbfc; }
    .id { display: block; color: #31485b; font-family: ui-monospace, SFMono-Regular, Consolas, monospace; font-size: .78rem; }
    .label { display: block; color: var(--muted); font-size: .76rem; }
    .badge {
      display: inline-block;
      white-space: nowrap;
      padding: 3px 8px;
      border-radius: 999px;
      font-size: .74rem;
      font-weight: 700;
    }
    .badge.active { color: #0a5f39; background: #dff4e9; }
    .badge.pending { color: #7b4900; background: #fff0d2; }
    .badge.due { color: #8e1812; background: #fde2df; }
    .badge.purged { color: #424a55; background: #e6e9ed; }
    .source { white-space: nowrap; color: #4e6274; }
    .empty { padding: 24px; color: var(--muted); text-align: center; }
    .legend { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 14px; }
    .policy-table { font-size: .82rem; }
    .policy-table tr[data-scope="默认"] td { background: #f3f8fa; }
    footer { margin-top: 26px; color: var(--muted); font-size: .8rem; text-align: center; }
    @media (max-width: 760px) {
      .shell { padding: 16px 12px 40px; }
      .hero { align-items: flex-start; flex-direction: column; padding: 22px; }
      .stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
      .toolbar { align-items: flex-start; flex-direction: column; }
      .toolbar input { width: 100%; }
    }
    @media print {
      body { background: white; }
      .shell { width: 100%; padding: 0; }
      .hero { color: var(--ink); background: white; box-shadow: none; border: 1px solid var(--line); }
      .hero p, .hero-meta span { color: var(--muted); }
      .print, .toolbar { display: none; }
      .card, .stat { box-shadow: none; break-inside: avoid; }
    }
  </style>
</head>
`
