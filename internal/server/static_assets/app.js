"use strict";

const state = {
  task: null,
  samples: [],
  rubrics: [],
  current: null,      // rubric being edited (draft) or viewed (published)
  editingId: null,    // null when editing an unpersisted candidate
  judgments: [],
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (res.status === 204) return null;
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body.message || `请求失败 (${res.status})`);
  }
  return body;
}

const $ = (id) => document.getElementById(id);

function toast(message, isError = false) {
  const el = $("toast");
  el.textContent = message;
  el.className = "toast" + (isError ? " error" : "");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 2600);
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function sampleTitle(id) {
  const sm = state.samples.find((x) => x.id === id);
  return sm ? sm.title : id;
}

async function loadAll() {
  const [tasks, samples] = await Promise.all([
    api("/api/tasks"),
    api("/api/samples"),
  ]);
  state.task = tasks[0] || null;
  state.samples = samples;
  if (state.task) {
    state.rubrics = await api(`/api/tasks/${state.task.id}/rubrics`);
    const active = state.rubrics.find((r) => r.id === state.task.currentRubricId)
      || state.rubrics[state.rubrics.length - 1];
    if (active) await openRubric(active.id);
  }
  renderTaskMeta();
  renderSamples();
  renderVersions();
}

function renderTaskMeta() {
  if (!state.task) return;
  $("taskMeta").textContent =
    `${state.task.name} · 当前发布版本 ${state.task.currentRubricId ? state.task.currentRubricId : "无"}`;
}

function renderSamples() {
  const box = $("sampleList");
  if (state.samples.length === 0) {
    box.innerHTML = '<p class="muted">暂无样例，点击“新建样例”添加。</p>';
    return;
  }
  box.innerHTML = state.samples.map((sm) => `
    <div class="sample-card" data-id="${esc(sm.id)}">
      <div class="title">
        <span>${esc(sm.title)}</span>
        <span class="tag ${sm.kind}">${sm.kind === "positive" ? "正样例" : "反样例"}</span>
      </div>
      <div class="content">${esc(sm.content)}</div>
      <div class="muted" style="margin-top:4px;font-size:11px">${esc(sm.id)}</div>
    </div>`).join("");
  box.querySelectorAll(".sample-card").forEach((card) => {
    card.addEventListener("click", () => openSampleDialog(card.dataset.id));
  });
}

function renderVersions() {
  const box = $("versionList");
  if (state.rubrics.length === 0) {
    box.innerHTML = '<p class="muted">暂无规则版本。</p>';
    return;
  }
  box.innerHTML = state.rubrics.map((r) => `
    <div class="version-item ${state.current && state.current.id === r.id ? "active" : ""}" data-id="${esc(r.id)}">
      <div class="vline">
        <span>v${r.version}</span>
        <span class="tag ${r.status}">${r.status === "published" ? "已发布" : "草稿"}</span>
      </div>
      <div class="vsub">维度 ${r.dimensions.length} 个 · ${r.publishedAt ? "发布于 " + esc(r.publishedAt) : "未发布"}</div>
    </div>`).join("");
  box.querySelectorAll(".version-item").forEach((item) => {
    item.addEventListener("click", () => openRubric(item.dataset.id));
  });
}

async function openRubric(id) {
  const rubric = await api(`/api/rubrics/${id}`);
  state.current = JSON.parse(JSON.stringify(rubric));
  state.editingId = id;
  state.judgments = await api(`/api/rubrics/${id}/judgments`);
  renderEditor();
  renderHistory();
  renderVersions();
}

function isPublished() {
  return state.current && state.current.status === "published";
}
