const state = {
  data: null,
  busy: false,
  toastTimer: null,
};

const $ = (selector) => document.querySelector(selector);
const numberFormat = new Intl.NumberFormat("zh-CN");

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[char]));
}

function formatInt(value) {
  return numberFormat.format(Math.round(Number(value || 0)));
}

function compact(value) {
  const n = Number(value || 0);
  if (n >= 100000000) return `${(n / 100000000).toFixed(2)} 亿`;
  if (n >= 10000) return `${(n / 10000).toFixed(2)} 万`;
  return formatInt(n);
}

function money(micros) {
  const yuan = Number(micros || 0) / 1000000;
  return `¥${yuan.toLocaleString("zh-CN", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

function timeText(iso, timeZone = "Asia/Shanghai") {
  if (!iso) return "—";
  try {
    const formatter = new Intl.DateTimeFormat("zh-CN", {
      timeZone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: false,
    });
    return formatter.format(new Date(iso)).replace(/\//g, "-");
  } catch {
    return String(iso);
  }
}

function periodText(period) {
  if (!period) return "—";
  return `${period.from} → ${period.to}`;
}

function kindText(kind) {
  return kind === "supplement" ? "迟到补充" : "标准版本";
}

function functionName(value) {
  const option = (state.data?.options?.functions || []).find((item) => item.value === value);
  return option?.label || value || "全部功能";
}

function modelName(value) {
  if (!value || value === "all") return "全部模型";
  return value;
}

async function api(path, options = {}) {
  const headers = { Accept: "application/json", ...(options.body ? { "Content-Type": "application/json" } : {}) };
  const response = await fetch(path, { ...options, headers: { ...headers, ...(options.headers || {}) } });
  let payload = null;
  const contentType = response.headers.get("content-type") || "";
  if (contentType.includes("application/json")) {
    payload = await response.json();
  }
  if (!response.ok) {
    throw new Error(payload?.error || `请求失败（${response.status}）`);
  }
  return payload;
}

function showToast(message, isError = false) {
  const toast = $("#toast");
  toast.textContent = message;
  toast.classList.toggle("error", isError);
  toast.classList.add("show");
  clearTimeout(state.toastTimer);
  state.toastTimer = setTimeout(() => toast.classList.remove("show"), 3600);
}

function setBusy(busy) {
  state.busy = busy;
  for (const selector of ["#generateBtn", "#simulateLateBtn", "#refreshBtn", "#applyFilters"]) {
    const button = $(selector);
    if (button) button.disabled = busy;
  }
  const generate = $("#generateBtn");
  if (busy) {
    generate.textContent = "处理中…";
    generate.classList.add("loading");
  } else {
    generate.classList.remove("loading");
    if (state.data) {
      renderActions(state.data);
    } else {
      generate.textContent = "生成标准导出";
    }
  }
}

function queryFromControls() {
  const params = new URLSearchParams();
  const from = $("#fromDate").value;
  const to = $("#toDate").value;
  const fn = $("#functionFilter").value;
  const model = $("#modelFilter").value;
  if (from) params.set("from", from);
  if (to) params.set("to", to);
  if (fn) params.set("function", fn);
  if (model) params.set("model", model);
  return params.toString();
}

async function loadDashboard(useControls = false) {
  if (state.busy) return;
  setBusy(true);
  try {
    const query = useControls ? queryFromControls() : "";
    const data = await api(`/api/dashboard${query ? `?${query}` : ""}`);
    state.data = data;
    renderAll(data);
  } catch (error) {
    showToast(error.message, true);
  } finally {
    setBusy(false);
  }
}

function syncControls(data) {
  $("#fromDate").value = data.period.from;
  $("#toDate").value = data.period.to;
  setSelectOptions($("#functionFilter"), data.options.functions, data.filters.function);
  setSelectOptions($("#modelFilter"), data.options.models, data.filters.model);
  $("#timezoneNote").textContent = `时区 ${data.period.timezone}`;
}

function setSelectOptions(select, options, selectedValue) {
  const optionsHTML = options
    .map((option) => `<option value="${escapeHTML(option.value)}">${escapeHTML(option.label)}</option>`)
    .join("");
  select.innerHTML = optionsHTML;
  if (options.some((option) => option.value === selectedValue)) {
    select.value = selectedValue;
  } else {
    select.value = "all";
  }
}

function renderAll(data) {
  syncControls(data);
  renderTenant(data);
  renderKPIs(data);
  renderChart(data);
  renderTable(data);
  renderActions(data);
  renderLateData(data);
  renderCaliber(data);
  renderExports(data);
  $("#chartRange").textContent = `${data.period.from} 至 ${data.period.to}`;
}

function renderTenant(data) {
  $("#tenantName").textContent = data.tenant.name;
  $("#tenantChip").title = `租户 ${data.tenant.id}`;
  $("#tenantAvatar").textContent = (data.tenant.name || "租").slice(0, 1);
}

function renderKPIs(data) {
  const summary = data.summary;
  $("#kpiCalls").textContent = formatInt(summary.calls);
  $("#kpiCallsFoot").textContent = `${data.rows.length} 个时间·功能·模型分组`;
  $("#kpiTokens").textContent = compact(summary.totalTokens);
  $("#kpiTokensFoot").textContent = `输入 ${compact(summary.inputTokens)} · 输出 ${compact(summary.outputTokens)}`;
  $("#kpiCache").textContent = compact(summary.cachedTokens);
  const cacheRatio = summary.inputTokens > 0
    ? ((summary.cachedTokens / summary.inputTokens) * 100).toFixed(1)
    : "0.0";
  $("#kpiCacheFoot").textContent = `占输入 ${cacheRatio}% · 费用 ${money(summary.cacheCostMicros)}`;
  $("#kpiTools").textContent = money(summary.toolCostMicros);
  $("#kpiToolsFoot").textContent = `${formatInt(summary.toolCalls)} 次工具调用 · 按上游账单累加`;
  $("#kpiTotal").textContent = money(summary.totalCostMicros);
  $("#kpiTotalFoot").textContent =
    `调用 ${money(summary.callCostMicros)} · Token ${money(summary.tokenCostMicros)}`;
}

function renderChart(data) {
  const svg = $("#dailyChart");
  const ns = "http://www.w3.org/2000/svg";
  svg.replaceChildren();
  const width = 760;
  const height = 210;
  const margin = { top: 24, right: 20, bottom: 42, left: 46 };
  const plotWidth = width - margin.left - margin.right;
  const plotHeight = height - margin.top - margin.bottom;

  const byDate = new Map();
  for (const row of data.rows) {
    const current = byDate.get(row.date) || { calls: 0, tokens: 0, cost: 0 };
    current.calls += row.calls;
    current.tokens += row.totalTokens;
    current.cost += row.totalCostMicros;
    byDate.set(row.date, current);
  }
  const points = [...byDate.entries()].sort((a, b) => a[0].localeCompare(b[0]));

  const defs = document.createElementNS(ns, "defs");
  const gradient = document.createElementNS(ns, "linearGradient");
  gradient.setAttribute("id", "barGradient");
  gradient.setAttribute("x1", "0");
  gradient.setAttribute("y1", "0");
  gradient.setAttribute("x2", "0");
  gradient.setAttribute("y2", "1");
  for (const [offset, color] of [["0%", "#2ba394"], ["100%", "#0d6d65"]]) {
    const stop = document.createElementNS(ns, "stop");
    stop.setAttribute("offset", offset);
    stop.setAttribute("stop-color", color);
    gradient.appendChild(stop);
  }
  defs.appendChild(gradient);
  svg.appendChild(defs);

  if (!points.length) {
    const text = document.createElementNS(ns, "text");
    text.setAttribute("x", String(width / 2));
    text.setAttribute("y", String(height / 2));
    text.setAttribute("text-anchor", "middle");
    text.setAttribute("class", "axis-label");
    text.textContent = "当前筛选没有用量数据";
    svg.appendChild(text);
    return;
  }

  const maxCalls = Math.max(1, ...points.map(([, value]) => value.calls));
  const gridCount = 4;
  for (let index = 0; index <= gridCount; index += 1) {
    const y = margin.top + (plotHeight * index) / gridCount;
    const line = document.createElementNS(ns, "line");
    line.setAttribute("x1", String(margin.left));
    line.setAttribute("y1", String(y));
    line.setAttribute("x2", String(width - margin.right));
    line.setAttribute("y2", String(y));
    line.setAttribute("class", "grid-line");
    svg.appendChild(line);
    if (index > 0) {
      const label = document.createElementNS(ns, "text");
      label.setAttribute("x", String(margin.left - 8));
      label.setAttribute("y", String(y + 3));
      label.setAttribute("text-anchor", "end");
      label.setAttribute("class", "axis-label");
      label.textContent = compact(Math.round(maxCalls * (gridCount - index) / gridCount));
      svg.appendChild(label);
    }
  }

  const slot = plotWidth / Math.max(points.length, 1);
  const barWidth = Math.min(34, Math.max(8, slot * 0.48));
  points.forEach(([date, value], index) => {
    const x = margin.left + slot * index + (slot - barWidth) / 2;
    const ratio = value.calls / maxCalls;
    const barHeight = Math.max(4, plotHeight * ratio);
    const y = margin.top + plotHeight - barHeight;

    const ghost = document.createElementNS(ns, "rect");
    ghost.setAttribute("x", String(x));
    ghost.setAttribute("y", String(margin.top));
    ghost.setAttribute("width", String(barWidth));
    ghost.setAttribute("height", String(plotHeight));
    ghost.setAttribute("class", "bar-ghost");
    svg.appendChild(ghost);

    const bar = document.createElementNS(ns, "rect");
    bar.setAttribute("x", String(x));
    bar.setAttribute("y", String(y));
    bar.setAttribute("width", String(barWidth));
    bar.setAttribute("height", String(barHeight));
    bar.setAttribute("class", "bar");
    const title = document.createElementNS(ns, "title");
    title.textContent = `${date}: ${formatInt(value.calls)} 次调用 · ${formatInt(value.tokens)} Token`;
    bar.appendChild(title);
    svg.appendChild(bar);

    const dayLabel = document.createElementNS(ns, "text");
    dayLabel.setAttribute("x", String(x + barWidth / 2));
    dayLabel.setAttribute("y", String(height - 18));
    dayLabel.setAttribute("class", "bar-label");
    dayLabel.textContent = date.slice(5);
    svg.appendChild(dayLabel);

    if (points.length <= 16) {
      const valueLabel = document.createElementNS(ns, "text");
      valueLabel.setAttribute("x", String(x + barWidth / 2));
      valueLabel.setAttribute("y", String(Math.max(margin.top + 10, y - 6)));
      valueLabel.setAttribute("class", "bar-value");
      valueLabel.textContent = compact(value.calls);
      svg.appendChild(valueLabel);
    }
  });
}

function renderTable(data) {
  const body = $("#breakdownBody");
  const foot = $("#breakdownFoot");
  $("#rowCount").textContent = `${data.rows.length} 行`;
  if (!data.rows.length) {
    body.innerHTML = `<tr><td colspan="9" class="empty-row">当前时间、功能与模型筛选下没有用量记录。</td></tr>`;
    foot.innerHTML = "";
    return;
  }
  body.innerHTML = data.rows.map((row) => `
    <tr>
      <td>${escapeHTML(row.date)}</td>
      <td>${escapeHTML(row.functionName)}</td>
      <td>${escapeHTML(row.model)}</td>
      <td class="num">${formatInt(row.calls)}</td>
      <td class="num">${formatInt(row.inputTokens)}</td>
      <td class="num">${formatInt(row.outputTokens)}</td>
      <td class="num">${formatInt(row.cachedTokens)}</td>
      <td class="num money">${money(row.toolCostMicros)}</td>
      <td class="num money">${money(row.totalCostMicros)}</td>
    </tr>
  `).join("");
  const summary = data.summary;
  foot.innerHTML = `
    <tr>
      <td colspan="3">合计 · ${data.rows.length} 个分组</td>
      <td class="num">${formatInt(summary.calls)}</td>
      <td class="num">${formatInt(summary.inputTokens)}</td>
      <td class="num">${formatInt(summary.outputTokens)}</td>
      <td class="num">${formatInt(summary.cachedTokens)}</td>
      <td class="num money">${money(summary.toolCostMicros)}</td>
      <td class="num money">${money(summary.totalCostMicros)}</td>
    </tr>
  `;
}

function matchingExports(data) {
  return (data.exports || []).filter((item) => (
    item.period?.from === data.period.from &&
    item.period?.to === data.period.to &&
    item.period?.timezone === data.period.timezone &&
    item.filters?.function === data.filters.function &&
    item.filters?.model === data.filters.model
  ));
}

function renderActions(data) {
  const pending = data.lateData.pending;
  const button = $("#generateBtn");
  button.textContent = pending > 0 ? `生成补充版本 (${pending})` : "生成标准导出";
  const status = $("#exportStatus");
  status.textContent = pending > 0 ? "待补充" : (data.exports.length ? "已生成" : "待生成");
  status.classList.toggle("warn", pending > 0);
  if (pending > 0) {
    $("#exportHint").textContent =
      `检测到 ${pending} 条迟到数据晚于基准导出到达。本次只生成迟到增量补充版本，历史文件保持原样。`;
  } else if (!data.lateData.hasBaseExport) {
    $("#exportHint").textContent = "当前区间还没有基准导出。本次生成完整标准版本，并冻结生成时点的口径。";
  } else {
    $("#exportHint").textContent = "当前区间的迟到数据已纳入导出。再次生成会创建新的标准版本，不会覆盖旧文件。";
  }
  $("#caliberFact").textContent = data.caliber.version;
  const matching = matchingExports(data);
  const nextVersion = matching.reduce((max, item) => Math.max(max, item.version || 0), 0) + 1;
  $("#versionFact").textContent = `v${nextVersion}`;
  $("#pendingFact").textContent = `${pending} 条`;
}

function renderLateData(data) {
  const late = data.lateData;
  const status = $("#lateStatus");
  status.textContent = late.pending > 0 ? `${late.pending} 条待补充` : `${late.total} 条已入汇总`;
  status.classList.toggle("warn", late.pending > 0);
  const list = $("#lateList");
  if (late.pending > 0) {
    list.innerHTML = late.pendingEvents.map((event) => `
      <div class="late-item">
        <div>
          <div class="late-title">${escapeHTML(event.functionName)} · ${escapeHTML(event.model)}</div>
          <div class="late-sub">发生在 ${escapeHTML(event.occurredAt.slice(0, 10))} · 收到于 ${escapeHTML(timeText(event.receivedAt, data.period.timezone))}</div>
        </div>
        <div class="late-num">${formatInt(event.calls)} 次调用</div>
      </div>
    `).join("");
    $("#lateCallout").textContent =
      "以下迟到数据晚于最近基准导出的生成时点，已在 data/late_events.json 持久化；生成补充版本后不会再重复计入增量。";
  } else {
    list.innerHTML = `
      <div class="late-empty">
        ${late.total > 0
          ? `当前区间共 ${late.total} 条迟到数据，已全部纳入现有导出或汇总。`
          : "当前区间还没有迟到数据。可通过下方按钮写入本地 mock 样例。"}
      </div>
    `;
    $("#lateCallout").textContent = "本地 mock 响应会写入 data/late_events.json；生成补充版本后，旧导出文件保持原样。";
  }
}

function renderCaliber(data) {
  $("#caliberVersion").textContent = data.caliber.version;
  $("#caliberLabel").textContent = data.caliber.label;
  $("#caliberEffective").textContent =
    `生效于 ${timeText(data.caliber.effectiveFrom, data.period.timezone)} · 绑定于生成时点`;
  const timeline = $("#caliberTimeline");
  timeline.innerHTML = (data.caliberVersions || []).map((version) => `
    <div class="timeline-row ${version.current ? "current" : ""}">
      <span class="timeline-dot"></span>
      <span>${escapeHTML(version.label)}</span>
      <span class="timeline-date">${escapeHTML(version.effectiveFrom.slice(0, 10))}</span>
    </div>
  `).join("");
}

function renderExports(data) {
  $("#exportCount").textContent = `${data.exports.length} 个版本`;
  const list = $("#exportList");
  if (!data.exports.length) {
    list.innerHTML = `<div class="export-empty">还没有导出文件。点击“生成标准导出”创建第一个不可变版本。</div>`;
    return;
  }
  list.innerHTML = data.exports.map((item) => `
    <div class="export-row">
      <div class="export-main">
        <small>${escapeHTML(timeText(item.generatedAt, data.period.timezone))}</small>
        <strong title="${escapeHTML(item.id)}">${escapeHTML(item.id)}</strong>
      </div>
      <span class="kind-badge ${item.kind === "supplement" ? "supplement" : ""}">${escapeHTML(kindText(item.kind))}</span>
      <div class="export-cell">
        <span>版本 · 区间</span>
        <strong title="${escapeHTML(periodText(item.period))}">v${item.version} · ${escapeHTML(item.period.from.slice(5))} → ${escapeHTML(item.period.to.slice(5))}</strong>
      </div>
      <div class="export-cell export-detail-cell">
        <span>事件 · 合计</span>
        <strong>${formatInt(item.eventCount)} 条 · ${money(item.summary.totalCostMicros)}</strong>
      </div>
      <div class="export-cell">
        <span>导出时点口径</span>
        <strong>${escapeHTML(item.caliberVersion)}</strong>
      </div>
      <div class="export-cell export-late-cell">
        <span>迟到数据</span>
        <strong>${item.lateEventCount} 条</strong>
      </div>
      <div class="export-actions-cell">
        <a class="link-btn" href="/api/exports/${encodeURIComponent(item.id)}/download/csv" download>CSV</a>
        <a class="link-btn" href="/api/exports/${encodeURIComponent(item.id)}/download/json" download>JSON</a>
        <button class="link-btn detail" type="button" data-detail="${escapeHTML(item.id)}">详情</button>
      </div>
    </div>
  `).join("");
}

async function openExportDetail(exportID) {
  try {
    const doc = await api(`/api/exports/${encodeURIComponent(exportID)}`);
    const timezone = doc.period?.timezone || state.data?.period?.timezone || "Asia/Shanghai";
    $("#dialogTitle").textContent = `v${doc.version} ${kindText(doc.kind)} · ${doc.exportId}`;
    const rules = Object.entries(doc.caliber.rules || {})
      .sort((a, b) => a[0].localeCompare(b[0]))
      .map(([key, value]) => `<div class="rule"><strong>${escapeHTML(key)}</strong> · ${escapeHTML(value)}</div>`)
      .join("");
    const rows = (doc.rows || []).map((row) => `
      <tr>
        <td>${escapeHTML(row.date)}</td>
        <td>${escapeHTML(row.functionName)}</td>
        <td>${escapeHTML(row.model)}</td>
        <td class="num">${formatInt(row.calls)}</td>
        <td class="num">${formatInt(row.inputTokens)}</td>
        <td class="num">${formatInt(row.outputTokens)}</td>
        <td class="num">${formatInt(row.cachedTokens)}</td>
        <td class="num">${money(row.toolCostMicros)}</td>
        <td class="num">${money(row.totalCostMicros)}</td>
      </tr>
    `).join("");
    const lateEvents = (doc.lateData?.events || []).map((event) => `
      <div class="rule"><strong>${escapeHTML(event.id)}</strong> · ${escapeHTML(event.function)} / ${escapeHTML(event.model)} · 发生 ${escapeHTML(event.occurredAt.slice(0, 10))} · 收到 ${escapeHTML(timeText(event.receivedAt, timezone))}</div>
    `).join("");
    $("#dialogContent").innerHTML = `
      <div class="detail-grid">
        <div class="detail-cell"><span>生成时点</span><strong>${escapeHTML(timeText(doc.generatedAt, timezone))}</strong></div>
        <div class="detail-cell"><span>统计区间</span><strong>${escapeHTML(periodText(doc.period))}</strong></div>
        <div class="detail-cell"><span>口径版本</span><strong>${escapeHTML(doc.caliber.version)}</strong></div>
        <div class="detail-cell"><span>口径生效 / 绑定</span><strong>${escapeHTML(doc.caliber.effectiveFrom.slice(0, 10))} / ${escapeHTML(timeText(doc.caliber.boundAt, timezone))}</strong></div>
        <div class="detail-cell"><span>租户</span><strong>${escapeHTML(doc.tenant.name)} (${escapeHTML(doc.tenant.id)})</strong></div>
        <div class="detail-cell"><span>基准导出</span><strong>${escapeHTML(doc.baseExportId || "无（标准版本）")}</strong></div>
        <div class="detail-cell"><span>事件 / 迟到</span><strong>${formatInt(doc.eventCount)} / ${formatInt(doc.lateData?.eventCount || 0)} 条</strong></div>
        <div class="detail-cell"><span>合计费用</span><strong>${money(doc.summary.totalCostMicros)}</strong></div>
      </div>
      <div class="detail-section">
        <h3>导出操作</h3>
        <div class="action-buttons">
          <a class="btn btn-ghost" href="/api/exports/${encodeURIComponent(doc.exportId)}/download/csv" download>下载 CSV</a>
          <a class="btn btn-ghost" href="/api/exports/${encodeURIComponent(doc.exportId)}/download/json" download>下载 JSON</a>
        </div>
      </div>
      <div class="detail-section">
        <h3>口径快照 · ${escapeHTML(doc.caliber.label)}</h3>
        <div class="rule-list">
          <div class="rule"><strong>selectionRule</strong> · ${escapeHTML(doc.caliber.selectionRule)}</div>
          ${rules}
        </div>
      </div>
      <div class="detail-section">
        <h3>分组明细</h3>
        <div class="dialog-table-wrap">
          <table class="dialog-table">
            <thead><tr><th>日期</th><th>功能</th><th>模型</th><th class="num">调用</th><th class="num">输入</th><th class="num">输出</th><th class="num">缓存</th><th class="num">工具费</th><th class="num">总费用</th></tr></thead>
            <tbody>${rows || `<tr><td colspan="9">没有分组数据</td></tr>`}</tbody>
          </table>
        </div>
      </div>
      ${lateEvents ? `<div class="detail-section"><h3>本版本纳入的迟到数据</h3><div class="rule-list">${lateEvents}</div></div>` : ""}
    `;
    const dialog = $("#exportDialog");
    dialog.showModal();
  } catch (error) {
    showToast(error.message, true);
  }
}

function currentExportPayload(kind = "auto") {
  return {
    from: $("#fromDate").value,
    to: $("#toDate").value,
    function: $("#functionFilter").value || "all",
    model: $("#modelFilter").value || "all",
    kind,
  };
}

async function generateExport() {
  if (state.busy || !state.data) return;
  const payload = currentExportPayload("auto");
  setBusy(true);
  let record = null;
  try {
    record = await api("/api/exports", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  } catch (error) {
    showToast(error.message, true);
  } finally {
    setBusy(false);
  }
  if (record) {
    const kind = record.kind === "supplement" ? "迟到补充版本" : "标准版本";
    showToast(`已生成${kind} v${record.version}，文件 ${record.id} 已写入 exports 目录。`);
    await loadDashboard(true);
  }
}

async function simulateLateArrival() {
  if (state.busy || !state.data) return;
  const payload = currentExportPayload("auto");
  delete payload.kind;
  setBusy(true);
  let result = null;
  try {
    result = await api("/api/demo/late-arrival", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  } catch (error) {
    showToast(error.message, true);
  } finally {
    setBusy(false);
  }
  if (result) {
    showToast(`迟到数据 ${result.event.id} 已写入 data/late_events.json，将在补充版本中体现。`);
    await loadDashboard(true);
  }
}

function bindEvents() {
  $("#applyFilters").addEventListener("click", () => loadDashboard(true));
  $("#refreshBtn").addEventListener("click", () => loadDashboard(true));
  $("#generateBtn").addEventListener("click", generateExport);
  $("#simulateLateBtn").addEventListener("click", simulateLateArrival);
  $("#exportList").addEventListener("click", (event) => {
    const button = event.target.closest("[data-detail]");
    if (button) openExportDetail(button.dataset.detail);
  });
  $("#closeDialog").addEventListener("click", () => $("#exportDialog").close());
  $("#exportDialog").addEventListener("click", (event) => {
    if (event.target === $("#exportDialog")) $("#exportDialog").close();
  });
  $("#fromDate").addEventListener("change", () => {
    if ($("#fromDate").value && $("#toDate").value && $("#fromDate").value > $("#toDate").value) {
      $("#toDate").value = $("#fromDate").value;
    }
  });
}

bindEvents();
loadDashboard(false);
