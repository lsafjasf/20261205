"use strict";

const state = { matrix: null, check: null };

async function api(path, options = {}) {
  const res = await fetch(path, {
    method: options.method || "GET",
    headers: {
      "Content-Type": "application/json",
      "X-Actor": "web-user",
    },
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || `HTTP ${res.status}`);
    err.payload = data;
    throw err;
  }
  return data;
}

function toast(message, isError = false) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.className = "toast show" + (isError ? " error" : "");
  setTimeout(() => { el.className = "toast"; }, 3600);
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

async function refresh() {
  const data = await api("/api/matrix");
  state.matrix = data.matrix;
  state.check = data.check;
  renderMatrix();
  renderCheck();
  await Promise.all([renderVersions(), renderAudit()]);
}

function renderMatrix() {
  const m = state.matrix;
  document.getElementById("updatedAt").textContent =
    "更新于 " + (m.updatedAt || "—");
  document.getElementById("tmplId").value = m.template.id;
  document.getElementById("tmplBody").value = m.template.body;
  document.getElementById("languages").value = (m.languages || []).join(", ");
  document.getElementById("models").value = (m.models || []).join(", ");
  document.getElementById("inputs").value = (m.inputs || [])
    .map((input) =>
      Object.entries(input.variables)
        .map(([k, v]) => `${k}=${v}`)
        .join("\n") + `\n__id=${input.id}`)
    .join("\n---\n");

  const rows = document.getElementById("resultRows");
  rows.innerHTML = "";
  for (const r of m.results || []) {
    const tr = document.createElement("tr");
    const confirmedBadge = r.confirmed
      ? `<span class="badge confirmed">已确认 · ${esc(r.confirmedBy)}</span>`
      : `<span class="muted">未确认</span>`;
    tr.innerHTML = `
      <td><strong>${esc(r.combo.inputId)}</strong><br>
        <span class="muted">${esc(r.combo.language)} · ${esc(r.combo.model)}</span></td>
      <td><span class="badge ${esc(r.status)}">${esc(r.status)}</span></td>
      <td><pre>${esc(r.expected)}</pre></td>
      <td><pre>${esc(r.actual || "（尚未运行）")}</pre></td>
      <td>${confirmedBadge}${r.confirmed ? `<pre class="muted">${esc(r.confirmNote || "")}</pre>` : ""}</td>
      <td class="row">
        <button class="secondary" data-action="edit" data-key="${esc(comboKey(r.combo))}">改期望</button>
        <button class="secondary" data-action="confirm" data-key="${esc(comboKey(r.combo))}">确认</button>
        <button class="secondary" data-action="run" data-key="${esc(comboKey(r.combo))}">单跑</button>
        <button class="danger" data-action="force" data-key="${esc(comboKey(r.combo))}">强制重跑</button>
      </td>`;
    rows.appendChild(tr);
  }
}

function comboKey(c) {
  return `${c.inputId}|${c.language}|${c.model}`;
}

function renderCheck() {
  const report = state.check;
  const el = document.getElementById("checkContent");
  if (!report.issues || report.issues.length === 0) {
    el.innerHTML = `<span class="badge pass">通过</span>
      共 ${report.totalCombos} 个组合，样本覆盖 ${report.coveredCombos} 个，失效 ${report.staleCombos} 个。`;
    return;
  }
  el.innerHTML =
    `<p><span class="badge ${report.ok ? "pass" : "fail"}">${report.ok ? "可运行" : "存在阻断项"}</span>
     共 ${report.totalCombos} 个组合，覆盖 ${report.coveredCombos} 个，失效 ${report.staleCombos} 个。</p>` +
    report.issues.map((issue) =>
      `<div class="issue ${issue.blocking ? "blocking" : ""}">
        <strong>${esc(issue.kind)}</strong>${issue.combo ? " · " + esc(issue.combo) : ""}
        <div class="muted">${esc(issue.detail)}${issue.blocking ? "（阻断运行）" : ""}</div>
      </div>`).join("");
}

async function renderVersions() {
  const data = await api("/api/versions");
  const rows = document.getElementById("versionRows");
  rows.innerHTML = "";
  for (const v of data.versions || []) {
    const tr = document.createElement("tr");
    tr.innerHTML = `
      <td>v${v.version}</td>
      <td><code>${esc((v.hash || "").slice(0, 16))}…</code></td>
      <td class="muted">${esc(v.reason || "")}</td>
      <td><button class="secondary" data-rollback="${v.version}">回退到此版本</button></td>`;
    rows.appendChild(tr);
  }
}

async function renderAudit() {
  const data = await api("/api/audit");
  const el = document.getElementById("auditContent");
  const events = (data.events || []).slice().reverse();
  if (events.length === 0) {
    el.textContent = "暂无审计事件。";
    return;
  }
  el.innerHTML = events.map((ev) => `
    <div class="issue">
      <strong>${esc(ev.action)}</strong>
      <span class="muted">${esc(ev.at)} · ${esc(ev.actor || "")}</span>
      ${ev.combos && ev.combos.length ? `<div class="muted">组合：${esc(ev.combos.join(", "))}</div>` : ""}
      ${ev.version ? `<div class="muted">版本：v${ev.version}</div>` : ""}
      ${ev.detail ? `<pre>${esc(ev.detail)}</pre>` : ""}
    </div>`).join("");
}

const dialog = {
  back: document.getElementById("dialogBack"),
  title: document.getElementById("dialogTitle"),
  label: document.getElementById("dialogLabel"),
  text: document.getElementById("dialogText"),
  onOk: null,
};

function openDialog(title, label, value, onOk) {
  dialog.title.textContent = title;
  dialog.label.textContent = label;
  dialog.text.value = value;
  dialog.onOk = onOk;
  dialog.back.classList.add("open");
}

document.getElementById("dialogCancel").addEventListener("click", () => {
  dialog.back.classList.remove("open");
});
document.getElementById("dialogOk").addEventListener("click", async () => {
  const fn = dialog.onOk;
  dialog.back.classList.remove("open");
  if (fn) await fn(dialog.text.value);
});

function parseInputs(text) {
  return text.split(/\n---\n/).map((block) => {
  const variables = {};
  let id = "";
  for (const line of block.split("\n")) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const eq = trimmed.indexOf("=");
    if (eq < 0) continue;
    const key = trimmed.slice(0, eq).trim();
    const value = trimmed.slice(eq + 1).trim();
    if (key === "__id") id = value;
    else variables[key] = value;
  }
  if (!id) throw new Error("每个输入组必须包含一行 __id=<组名>");
  return { id, variables };
  });
}

document.getElementById("btnSaveMeta").addEventListener("click", async () => {
  try {
    const body = {
      template: {
        id: document.getElementById("tmplId").value.trim(),
        body: document.getElementById("tmplBody").value,
        version: (state.matrix.template.version || 1) + 1,
      },
      inputs: parseInputs(document.getElementById("inputs").value),
      languages: document.getElementById("languages").value.split(",").map((s) => s.trim()).filter(Boolean),
      models: document.getElementById("models").value.split(",").map((s) => s.trim()).filter(Boolean),
    };
    await api("/api/matrix", { method: "PUT", body });
    toast("模板与维度已保存，受影响组合已标记为待重跑");
    await refresh();
  } catch (err) {
    toast(err.message, true);
  }
});

document.getElementById("btnCheck").addEventListener("click", async () => {
  try {
    state.check = await api("/api/check");
    renderCheck();
  } catch (err) {
    toast(err.message, true);
  }
});

async function runAll(force) {
  try {
    const data = await api("/api/run", { method: "POST", body: { force } });
    const s = data.summary;
    toast(`运行完成：执行 ${s.ran.length}，跳过已确认 ${s.skippedConfirmed.length}，失败 ${s.failed.length}`);
    await refresh();
  } catch (err) {
    if (err.payload && err.payload.summary) {
      state.matrix = err.payload.matrix;
      state.check = err.payload.summary.report;
      renderMatrix();
      renderCheck();
      toast("运行被阻断：请先修复检查报告中的问题", true);
    } else {
      toast(err.message, true);
    }
  }
}

document.getElementById("btnRun").addEventListener("click", () => runAll(false));

document.getElementById("btnRerun").addEventListener("click", async () => {
  try {
    const data = await api("/api/rerun-affected", { method: "POST" });
    toast(`增量重跑完成：执行 ${data.summary.ran.length} 个，跳过已确认 ${data.summary.skippedConfirmed.length} 个`);
    await refresh();
  } catch (err) {
    toast(err.message, true);
  }
});

document.getElementById("btnExport").addEventListener("click", async () => {
  try {
    const data = await api("/api/export", { method: "POST" });
    toast(`测试包已导出：${data.path}（${data.manifest.cases.length} 个用例）`);
  } catch (err) {
    toast(err.message, true);
  }
});

document.getElementById("resultRows").addEventListener("click", async (event) => {
  const btn = event.target.closest("button[data-action]");
  if (!btn) return;
  const key = btn.dataset.key;
  const action = btn.dataset.action;
  const result = state.matrix.results.find((r) => comboKey(r.combo) === key);
  try {
    if (action === "edit") {
      openDialog("编辑期望输出", key, result.expected, async (value) => {
        await api("/api/results/expected", { method: "PUT", body: { key, expected: value } });
        toast("期望输出已更新，仅该组合会在下次增量运行时重跑");
        await refresh();
      });
    } else if (action === "confirm") {
      openDialog("人工确认结果", `确认组合 ${key}，填写备注`, result.confirmNote || "", async (note) => {
        await api("/api/results/confirm", { method: "POST", body: { key, note } });
        toast("已记录人工确认，批量运行不会覆盖该结果");
        await refresh();
      });
    } else if (action === "run" || action === "force") {
      const data = await api("/api/run", {
        method: "POST",
        body: { keys: [key], force: action === "force" },
      });
      toast(action === "force" ? "已强制重跑（覆盖确认状态）" : "单组合运行完成");
      if (data.summary.failed.length) toast(`组合 ${key} 校验失败`, true);
      await refresh();
    }
  } catch (err) {
    toast(err.message, true);
  }
});

document.getElementById("versionRows").addEventListener("click", async (event) => {
  const btn = event.target.closest("button[data-rollback]");
  if (!btn) return;
  const version = Number(btn.dataset.rollback);
  if (!confirm(`确认回退到 v${version}？当前状态会先自动备份。`)) return;
  try {
    await api("/api/rollback", { method: "POST", body: { version } });
    toast(`已回退到 v${version}，操作已写入审计日志`);
    await refresh();
  } catch (err) {
    toast(err.message, true);
  }
});

refresh().catch((err) => toast(err.message, true));
