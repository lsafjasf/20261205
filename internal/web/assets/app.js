"use strict";

let view = null;
let pollTimer = null;

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(body.error || `请求失败 ${res.status}`);
    err.body = body;
    throw err;
  }
  return body;
}

function toast(message, kind = "ok") {
  const el = $("toast");
  el.textContent = message;
  el.className = `toast show ${kind}`;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { el.className = "toast"; }, 2600);
}

function fmt(n) {
  return new Intl.NumberFormat("zh-CN").format(n);
}

function pct(used, allocated) {
  if (allocated <= 0) return used > 0 ? 100 : 0;
  return Math.min(100, (used / allocated) * 100);
}

function orderedBlocks() {
  const blocks = [...view.state.blocks];
  const rank = { over: 0, warning: 1, ok: 2 };
  const mode = $("sortMode").value;
  if (mode === "status") {
    blocks.sort((a, b) => rank[a.status] - rank[b.status] || b.used - a.used);
  } else if (mode === "usage") {
    blocks.sort((a, b) => (b.used / Math.max(1, b.allocated)) - (a.used / Math.max(1, a.allocated)));
  }
  return blocks;
}

function renderSummary() {
  const s = view.summary;
  const overClass = (on, warn) => (on ? "over" : warn ? "warn" : "");
  const reserveWarn = s.reserveAllocated >= 0 && s.reserveAllocated < s.totalLimit * 0.05;
  $("summary").innerHTML = `
    <div class="stat">
      <div class="label">预算总量（真实 Token）</div>
      <div class="value">${fmt(s.totalLimit)}</div>
    </div>
    <div class="stat ${overClass(s.usageOver)}">
      <div class="label">总占用 ${s.usageOver ? "· 已超限" : ""}</div>
      <div class="value">${fmt(s.totalUsed)}${s.usageOver ? ` (+${fmt(s.usageOverTokens)})` : ""}</div>
    </div>
    <div class="stat ${overClass(s.allocateOver)}">
      <div class="label">分配超限差值${s.allocateOver ? " · 已超限" : ""}</div>
      <div class="value">${s.allocateOver ? fmt(s.allocateOverTokens) : "0"}</div>
    </div>
    <div class="stat ${overClass(false, reserveWarn)}">
      <div class="label">保留空间（自动推导）</div>
      <div class="value ${s.reserveAllocated < 0 ? "negative" : ""}">${fmt(s.reserveAllocated)}</div>
    </div>
    <div class="stat">
      <div class="label">总占用率（仅展示，不用于判定）</div>
      <div class="value">${(s.usedRatio * 100).toFixed(2)}%</div>
    </div>`;
}

function statusBadge(b) {
  if (b.processing) return `<span class="badge processing">处理中…</span>`;
  const label = { ok: "正常", warning: "接近上限", over: "超限" }[b.status] || b.status;
  return `<span class="badge ${b.status}">${label}</span>`;
}

function renderBlocks() {
  const host = $("blocks");
  host.innerHTML = "";
  for (const b of orderedBlocks()) {
    const card = document.createElement("article");
    card.className = `block-card ${b.status} ${b.locked ? "locked" : ""}`;
    const remaining = b.allocated - b.used;
    const fillClass = b.key === "reserve" ? "reserve" : b.status;
    const overNote = remaining < 0
      ? `<div class="compress-note failed">超限 ${fmt(Math.abs(remaining))} Token（真实差值，未做比例缩放）</div>`
      : "";
    const lockText = b.locked ? "解锁" : "锁定";
    const disabled = b.locked || b.derived ? "disabled" : "";
    const c = b.compress;
    const compressNote = c
      ? `<div class="compress-note ${c.status === "over" ? "failed" : "saved"}">
           ${c.status === "over" ? `压缩失败：${escapeHtml(c.error)}`
             : `压缩 ${fmt(c.beforeTokens)} → ${fmt(c.afterTokens)}，节省 ${fmt(c.savedTokens)} Token（${(c.ratio * 100).toFixed(1)}%）`}
         </div>`
      : `<div class="compress-note">尚未执行本地 mock 压缩</div>`;

    card.innerHTML = `
      <div class="card-head">
        <h3>${b.label} <span class="badge">${b.key}</span></h3>
        ${statusBadge(b)}
      </div>
      <div class="meter" title="条形宽度封顶 100%，超限由徽标与 Token 差值显式表达">
        <div class="fill ${fillClass}" style="width:${pct(b.used, b.allocated)}%"></div>
      </div>
      <div class="numbers">
        <div><span class="k">真实占用</span><span class="v">${fmt(b.used)}</span></div>
        <div><span class="k">分配量</span><span class="v">${fmt(b.allocated)}</span></div>
        <div><span class="k">保留差异范围</span><span class="v ${remaining < 0 ? "negative" : ""}">${fmt(remaining)}</span></div>
      </div>
      ${overNote}
      <div class="alloc-row">
        <input type="number" min="0" value="${b.allocated}" data-alloc="${b.key}"
          ${b.derived ? "disabled" : disabled} title="${b.derived ? "保留空间自动推导" : ""}" />
        <button type="button" data-action="alloc" data-key="${b.key}" ${b.derived || b.locked ? "disabled" : ""}>应用分配</button>
      </div>
      <textarea class="content-box" data-content="${b.key}" ${disabled}
        placeholder="${b.derived ? "保留空间无内容" : "编辑内容后失焦自动保存并重算 Token"}">${escapeHtml(b.content)}</textarea>
      <div class="card-actions">
        <button type="button" data-action="lock" data-key="${b.key}" ${b.derived ? "disabled" : ""}>${b.locked ? "🔓 " + lockText : "🔒 " + lockText}</button>
        <button type="button" data-action="compress" data-key="${b.key}" ${b.derived || b.processing ? "disabled" : ""}>本地 mock 压缩</button>
      </div>
      ${compressNote}`;
    host.appendChild(card);
  }
}

function escapeHtml(s) {
  return String(s ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function renderPanels() {
  const comps = view.state.blocks
    .filter((b) => b.compress)
    .map((b) => {
      const c = b.compress;
      return `<div class="log-item ${c.status === "over" ? "failed" : ""}">
        <div><strong>${b.label}</strong>：
          ${c.status === "over" ? "失败 — " + escapeHtml(c.error)
            : `${fmt(c.beforeTokens)} → ${fmt(c.afterTokens)} Token，节省 ${fmt(c.savedTokens)}`}
        </div>
        <div class="meta">${c.at}</div>
      </div>`;
    }).join("");
  $("compressLog").innerHTML = comps || `<div class="empty">暂无压缩记录</div>`;

  $("snapshotList").innerHTML = view.state.snapshots.map((s) => `
    <div class="log-item">
      <div><strong>${escapeHtml(s.reason)}</strong> · ${s.blocks.length} 块 · 总量 ${fmt(s.totalLimit)}</div>
      <div class="meta">快照 ${s.id} · 回执 ${s.receipt.id} · ${s.at}</div>
      <div class="meta">校验和 ${s.receipt.checksum.slice(0, 24)}…</div>
    </div>`).join("") || `<div class="empty">暂无快照</div>`;

  $("failureList").innerHTML = view.state.failures.map((f) => `
    <div class="log-item failed">
      <div><strong>${f.blockKey}</strong> · ${f.action} — ${escapeHtml(f.error)}</div>
      <div class="meta">${f.id} · ${f.at}</div>
    </div>`).join("") || `<div class="empty">暂无失败记录</div>`;

  $("engineMeta").textContent =
    `计算引擎 ${view.engine.kind}（${view.engine.goVersion}）：${view.engine.description}`;
}

function renderAll() {
  if (!view) return;
  renderSummary();
  renderBlocks();
  renderPanels();
  const anyProcessing = view.state.blocks.some((b) => b.processing);
  if (anyProcessing && !pollTimer) {
    pollTimer = setInterval(refresh, 700);
  } else if (!anyProcessing && pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
}

async function refresh() {
  view = await api("/api/state");
  renderAll();
}

async function mutate(path, payload, okMsg) {
  try {
    const body = await api(path, { method: "POST", body: JSON.stringify(payload) });
    if (body.state) view = body.state;
    if (body.failure) toast(`已拒绝：${body.failure.error}`, "error");
    else toast(okMsg, "ok");
    renderAll();
  } catch (err) {
    toast(err.message, "error");
  }
}

document.addEventListener("click", async (ev) => {
  const btn = ev.target.closest("button[data-action]");
  if (!btn) return;
  const { action, key } = btn.dataset;
  if (action === "alloc") {
    const input = document.querySelector(`input[data-alloc="${key}"]`);
    await mutate(`/api/blocks/${key}/allocation`, { allocated: Number(input.value) }, "分配已更新，状态已即时刷新");
  } else if (action === "lock") {
    const block = view.state.blocks.find((b) => b.key === key);
    await mutate(`/api/blocks/${key}/lock`, { locked: !block.locked }, block.locked ? "已解锁" : "已锁定");
  } else if (action === "compress") {
    try {
      await api(`/api/blocks/${key}/compress`, { method: "POST", body: "{}" });
      toast("本地 mock 压缩处理中…", "ok");
      refresh();
    } catch (err) {
      toast(err.message, "error");
    }
  }
});

document.addEventListener("change", (ev) => {
  if (ev.target.matches("select#sortMode")) renderAll();
});

document.addEventListener("focusout", async (ev) => {
  const ta = ev.target.closest("textarea[data-content]");
  if (!ta || ta.disabled) return;
  const key = ta.dataset.content;
  const block = view.state.blocks.find((b) => b.key === key);
  if (block.content === ta.value) return;
  await mutate(`/api/blocks/${key}/content`, { content: ta.value }, "内容已保存，Token 已重算");
});

$("refreshBtn").addEventListener("click", () => refresh().then(() => toast("已从接口重新读取")));
$("snapshotBtn").addEventListener("click", async () => {
  try {
    const body = await api("/api/snapshots", {
      method: "POST",
      body: JSON.stringify({ reason: "手动快照：锁定段与分配快照" }),
    });
    view = body.state;
    renderAll();
    toast(`快照 ${body.snapshot.id} 已连同回执持久化`, "ok");
  } catch (err) {
    toast(err.message, "error");
  }
});

refresh().catch((err) => toast(err.message, "error"));
