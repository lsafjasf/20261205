const state = { data: null, dim: "feature" };

const dimLabels = { feature: "功能", team: "团队", customer: "客户" };
const dimKeys = { feature: "feature", team: "team", customer: "customer" };

function esc(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function money(value, currency) {
  if (value === null || value === undefined) return "—";
  try {
    return new Intl.NumberFormat("en-US", {
      style: "currency",
      currency: currency || "USD",
      maximumFractionDigits: 4,
    }).format(value);
  } catch {
    return `${value.toFixed(4)} ${currency || ""}`;
  }
}

function num(value) {
  return (value ?? 0).toLocaleString("en-US");
}

function day(value) {
  return value ? String(value).slice(0, 10) : "—";
}

function stamp(value) {
  if (!value) return "—";
  return String(value).replace("T", " ").slice(0, 16) + " UTC";
}

function completeBadge(bucket) {
  if (!bucket) return '<span class="badge partial">无数据</span>';
  return bucket.complete
    ? '<span class="badge good">完整</span>'
    : '<span class="badge partial">缺失 ' + num(bucket.missing_events) + ' 条</span>';
}

function table(headers, rows, emptyMessage) {
  if (!rows.length) {
    return `<tbody><tr><td colspan="${headers.length}" class="muted">${esc(emptyMessage)}</td></tr></tbody>`;
  }
  const head = headers.map((h) => `<th>${esc(h)}</th>`).join("");
  const body = rows
    .map((row) => "<tr>" + row.map((cell) => `<td>${cell}</td>`).join("") + "</tr>")
    .join("");
  return `<thead><tr>${head}</tr></thead><tbody>${body}</tbody>`;
}

async function load() {
  const status = document.getElementById("status");
  status.textContent = "加载中…";
  status.classList.remove("error");
  const params = new URLSearchParams();
  const from = document.getElementById("from").value.trim();
  const to = document.getElementById("to").value.trim();
  const asof = document.getElementById("asof").value.trim();
  if (from) params.set("from", from);
  if (to) params.set("to", to);
  if (asof) params.set("as_of", asof);
  try {
    const response = await fetch("/api/analysis?" + params.toString(), { cache: "no-store" });
    const payload = await response.json();
    if (!response.ok) throw new Error(payload.detail || payload.error || response.statusText);
    state.data = payload;
    if (!from) document.getElementById("from").value = payload.from;
    if (!to) document.getElementById("to").value = payload.to;
    if (!asof) document.getElementById("asof").value = day(payload.as_of);
    render();
    status.textContent = `已加载 ${payload.from} — ${payload.to}，生成 ${stamp(payload.generated_at)}`;
  } catch (error) {
    status.textContent = "加载失败：" + error.message;
    status.classList.add("error");
  }
}

function render() {
  if (!state.data) return;
  renderSummary();
  renderRecompute();
  renderPeriods();
  renderDimension();
  renderAdjustments();
  renderMissing();
  renderRules();
}

function renderSummary() {
  const data = state.data;
  const t = data.totals || {};
  const missing = t.missing_events ?? 0;
  const cards = [
    ["总成本", money(t.total_cost, t.currency), t.complete ? "已确认金额" : "部分已知，缺失事件不计为零"],
    ["调用", money(t.call_cost, t.currency), "首次成功调用的 token 费用"],
    ["重试", money(t.retry_cost, t.currency), `${num(t.retry_attempts)} 次重试`],
    ["缓存", money(t.cache_cost, t.currency), `${num(t.cache_read_tokens)} 读 / ${num(t.cache_write_tokens)} 写 token`],
    ["工具", money(t.tool_cost, t.currency), `${num(t.tool_calls)} 次工具调用`],
    ["跨期调整", money(t.adjustment_cost, t.currency), "已批准且已生效的调整"],
    ["缺失成本", num(missing), missing ? "请在下方缺失清单核查" : "无缺失"],
  ];
  document.getElementById("summary").innerHTML = cards
    .map(
      ([label, value, note]) => `
      <div class="card">
        <div class="label">${esc(label)}</div>
        <div class="value">${esc(value)}</div>
        <div class="note">${esc(note)}</div>
      </div>`
    )
    .join("");
}

function renderRecompute() {
  const info = state.data.recompute || {};
  const intervals = (info.affected_intervals || [])
    .map((iv) => `<span class="chip">${esc(day(iv.from))} → ${esc(day(iv.to))}</span>`)
    .join("") || '<span class="muted">无变更区间</span>';
  const recomputed = (info.recomputed_periods || []).map((p) => `<span class="chip">${esc(p)}</span>`).join("") || "—";
  const reused = (info.reused_periods || []).map((p) => `<span class="chip">${esc(p)}</span>`).join("") || "—";
  document.getElementById("recompute").innerHTML = `
    <p>本次受影响区间：${intervals}</p>
    <p><strong>重算周期</strong> ${recomputed}</p>
    <p><strong>复用快照</strong> ${reused}</p>
    <p>预算或价格版本变化时，只重建区间内的周期快照；其余周期直接复用。</p>`;
}

function renderPeriods() {
  const data = state.data;
  const rows = (data.periods || []).map((p) => {
    const t = p.totals || {};
    return [
      `<strong>${esc(p.period)}</strong>`,
      completeBadge(t),
      `<span class="num">${esc(money(t.call_cost, t.currency))}</span>`,
      `<span class="num">${esc(money(t.retry_cost, t.currency))}</span>`,
      `<span class="num">${esc(money(t.cache_cost, t.currency))}</span>`,
      `<span class="num">${esc(money(t.tool_cost, t.currency))}</span>`,
      `<span class="num">${esc(money(t.adjustment_cost, t.currency))}</span>`,
      `<span class="num">${esc(money(t.total_cost, t.currency))}</span>`,
      num(t.missing_events),
      num(p.event_count),
    ];
  });
  document.getElementById("periods").innerHTML = table(
    ["周期", "状态", "调用", "重试", "缓存", "工具", "调整", "合计", "缺失", "事件数"],
    rows,
    "没有可读取的周期数据"
  );
}

function renderDimension() {
  const dim = state.dim;
  const buckets = {};
  for (const period of state.data.periods || []) {
    const map = (period.dimensions || {})[dim] || {};
    for (const [key, bucket] of Object.entries(map)) {
      const current = buckets[key] || {
        currency: bucket.currency,
        call_cost: 0, retry_cost: 0, cache_cost: 0, tool_cost: 0,
        adjustment_cost: 0, total_cost: 0, missing_events: 0,
        known_events: 0, complete: true, retry_attempts: 0, tool_calls: 0,
        manual_rule_ids: [], budget: null,
      };
      for (const field of ["call_cost", "retry_cost", "cache_cost", "tool_cost", "adjustment_cost", "total_cost"]) {
        current[field] += bucket[field] || 0;
      }
      current.missing_events += bucket.missing_events || 0;
      current.known_events += bucket.known_events || 0;
      current.retry_attempts += bucket.retry_attempts || 0;
      current.tool_calls += bucket.tool_calls || 0;
      current.complete = current.complete && bucket.complete;
      current.manual_rule_ids = [...new Set([...current.manual_rule_ids, ...(bucket.manual_rule_ids || [])])];
      if (bucket.budget) {
        if (!current.budget) {
          current.budget = structuredClone(bucket.budget);
        } else {
          current.budget.spent += bucket.budget.spent || 0;
          current.budget.spend_complete = current.budget.spend_complete && bucket.budget.spend_complete;
          if (current.budget.known && bucket.budget.known) {
            if (current.budget.amount !== null && bucket.budget.amount !== null) {
              current.budget.amount += bucket.budget.amount;
            } else {
              current.budget.amount = null;
            }
          } else {
            current.budget.known = false;
            current.budget.amount = null;
          }
        }
      }
      buckets[key] = current;
    }
  }
  for (const bucket of Object.values(buckets)) {
    if (bucket.budget) {
      bucket.budget.variance =
        bucket.budget.known &&
        bucket.budget.amount !== null &&
        bucket.budget.spend_complete
          ? bucket.budget.spent - bucket.budget.amount
          : null;
    }
  }
  const rows = Object.entries(buckets)
    .sort((a, b) => b[1].total_cost - a[1].total_cost)
    .map(([key, b]) => {
      const budget = b.budget;
      let budgetAmount = "—";
      let variance = "—";
      let budgetNote = "未配置";
      if (budget && budget.known) {
        budgetAmount = money(budget.amount, budget.currency || b.currency);
        variance = money(budget.variance, budget.currency || b.currency);
        budgetNote = budget.spend_complete ? "可比较" : "支出不完整";
      }
      const rules = (b.manual_rule_ids || [])
        .map((id) => `<span class="badge rule">${esc(id)}</span>`)
        .join("") || '<span class="muted">—</span>';
      return [
        `<strong>${esc(key || "未归因")}</strong>`,
        `<span class="num">${esc(money(b.total_cost, b.currency))}</span>`,
        `<span class="num">${esc(money(b.call_cost, b.currency))}</span>`,
        `<span class="num">${esc(money(b.retry_cost, b.currency))}</span>`,
        `<span class="num">${esc(money(b.cache_cost, b.currency))}</span>`,
        `<span class="num">${esc(money(b.tool_cost, b.currency))}</span>`,
        `<span class="num">${esc(money(b.adjustment_cost, b.currency))}</span>`,
        `<span class="num">${esc(budgetAmount)}</span>`,
        `<span class="num">${esc(variance)}</span>`,
        budgetNote,
        b.complete ? "—" : num(b.missing_events),
        rules,
      ];
    });
  document.getElementById("dimension").innerHTML = table(
    [dimLabels[dim], "合计", "调用", "重试", "缓存", "工具", "调整", "预算", "差异", "预算状态", "缺失", "人工规则"],
    rows,
    "当前维度没有数据"
  );
}

function renderAdjustments() {
  const rows = (state.data.adjustments || []).map((a) => [
    `<strong>${esc(a.id)}</strong>`,
    esc(a.source_period),
    esc(a.target_period),
    `${esc(dimLabels[a.scope] || a.scope)} / ${esc(a.key)}`,
    `<span class="num">${esc(money(a.amount, a.currency))}</span>`,
    `<span class="explain">${esc(a.explanation || a.reason)}</span>`,
    esc(a.approval?.approver || "—"),
    esc(stamp(a.approval?.approved_at)),
    esc(day(a.effective_from)),
  ]);
  document.getElementById("adjustments").innerHTML = table(
    ["调整", "转出", "转入", "归因", "金额", "解释", "审批人", "审批时间", "生效时间"],
    rows,
    "当前区间没有已批准并生效的跨期调整"
  );
}

function renderMissing() {
  const rows = (state.data.missing_costs || []).map((m) => [
    `<strong>${esc(m.event_id)}</strong>`,
    esc(m.period),
    `${esc(m.feature)} / ${esc(m.team)} / ${esc(m.customer)}`,
    esc(m.model || m.tool || "—"),
    (m.components || []).map((c) => `<span class="badge pending">${esc(c)}</span>`).join(" "),
    `<span class="explain">${esc(m.reason)}</span>`,
  ]);
  document.getElementById("missing").innerHTML = table(
    ["事件", "周期", "功能 / 团队 / 客户", "模型 / 工具", "缺失分项", "原因"],
    rows,
    "没有缺失成本；所有事件均有可解析的价格和用量"
  );
}

function renderRules() {
  const rows = (state.data.rules || []).map((r) => [
    `<strong>${esc(r.id)}</strong>`,
    "v" + esc(r.revision),
    `<span class="badge ${r.approval?.status === "approved" ? "good" : "pending"}">${esc(r.approval?.status || "unknown")}</span>`,
    esc(r.approval?.approver || "—"),
    esc(stamp(r.approval?.approved_at)),
    `${esc(day(r.effective_from))} → ${esc(day(r.effective_to || "长期"))}`,
    `<span class="explain">${esc(JSON.stringify(r.match))}<br>${esc(JSON.stringify(r.assign))}</span>`,
    `<span class="explain">${esc(r.reason)}</span>`,
    r.archived_at ? `<span class="badge partial">归档 ${esc(day(r.archived_at))}</span>` : "现行",
  ]);
  document.getElementById("rules").innerHTML = table(
    ["规则", "版本", "审批", "审批人", "审批时间", "生效区间", "匹配 / 归因", "原因", "状态"],
    rows,
    "没有人工规则归档"
  );
}

document.getElementById("refresh").addEventListener("click", load);
for (const button of document.querySelectorAll("#dim-tabs button")) {
  button.addEventListener("click", () => {
    state.dim = button.dataset.dim;
    for (const other of document.querySelectorAll("#dim-tabs button")) {
      other.classList.toggle("active", other === button);
    }
    renderDimension();
  });
}
load();
