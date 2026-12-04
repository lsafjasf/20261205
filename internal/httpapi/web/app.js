const page = {
  models: [],
  dependencies: [],
  batches: [],
  snapshotIndex: [],
  snapshots: [],
  gaps: null,
  editingModel: null,
  editingDependency: null,
};

const kindLabels = {
  prompt: "提示词",
  tool: "工具",
  eval: "评测",
  application: "应用",
};

const dependencyStatusLabels = {
  ready: "已验证",
  unverified: "待验证",
  unmigrated: "未迁移",
  missing_capability: "缺少能力",
  unknown_capability: "能力未知",
  unknown_target: "目标未知",
  unknown_source: "来源未知",
};

const batchStatusLabels = {
  draft: "草稿",
  running: "运行中",
  paused: "已暂停",
  rolled_back: "已回滚",
  verified: "已验证",
};

const modelStatusLabels = {
  active: "服务中",
  retiring: "待退役",
  retired: "已下线",
};

const compatibilityLabels = {
  compatible: "兼容",
  missing: "缺少能力",
  unknown: "能力未知",
};

const $ = (selector) => document.querySelector(selector);
const esc = (value) => String(value ?? "").replace(/[&<>"']/g, (char) => ({
  "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
}[char]));
const splitList = (value) => String(value ?? "").split(/[,，\n]/).map((item) => item.trim()).filter(Boolean);
const capTags = (values) => values && values.length
  ? values.map((value) => `<span class="cap">${esc(value)}</span>`).join("")
  : `<span class="small-muted">无</span>`;
const statusChip = (value, label) => `<span class="status ${esc(value)}">${esc(label || value)}</span>`;
const formatTime = (value) => value ? new Date(value).toLocaleString("zh-CN", { hour12: false }) : "—";
const today = () => {
  const date = new Date();
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
  return local.toISOString().slice(0, 10);
};

async function api(path, options = {}) {
  const init = { ...options, headers: { ...(options.headers || {}) } };
  if (init.body && typeof init.body !== "string") {
    init.body = JSON.stringify(init.body);
    init.headers["Content-Type"] = "application/json";
  }
  const response = await fetch(path, init);
  const text = await response.text();
  let data = null;
  if (text) {
    try { data = JSON.parse(text); } catch { data = { error: text }; }
  }
  if (!response.ok) {
    throw new Error(data?.error || `请求失败（HTTP ${response.status}）`);
  }
  return data;
}

let toastTimer = null;
function toast(message, isError = false) {
  const element = $("#toast");
  element.textContent = message;
  element.classList.toggle("error", isError);
  element.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => element.classList.remove("show"), isError ? 4800 : 2500);
}

async function loadAll() {
  const [state, gaps, snapshots] = await Promise.all([
    api("/api/state"),
    api("/api/gaps"),
    api("/api/snapshots"),
  ]);
  page.models = state.models || [];
  page.dependencies = state.dependencies || [];
  page.batches = state.batches || [];
  page.snapshotIndex = state.snapshot_index || [];
  page.gaps = gaps;
  page.snapshots = snapshots || [];
  renderAll();
}

function renderAll() {
  renderStats();
  renderModels();
  renderGaps();
  renderDependencies();
  renderBatches();
  renderSnapshots();
  renderSelectors();
}

function renderStats() {
  const blocking = page.gaps?.summary?.blocking || 0;
  const retired = page.models.filter((model) => model.status === "retired").length;
  $("#stats").innerHTML = [
    statCard("退役日历", page.models.length, "个模型版本"),
    statCard("关联依赖", page.dependencies.length, "提示词 / 工具 / 评测 / 应用"),
    statCard("当前缺口", blocking, blocking ? "需要处理" : "无阻断项"),
    statCard("JSON 快照", page.snapshots.length, `${retired} 个模型已下线`),
  ].join("");
  $("#calendar-count").textContent = `${page.models.length} 个版本`;
  $("#gap-total").textContent = `${page.gaps?.items?.length || 0} 条依赖`;
  $("#snapshot-count").textContent = `${page.snapshots.length} 份`;
}

function statCard(label, value, hint) {
  return `<div class="stat"><span>${label}</span><strong>${value} <small>${hint}</small></strong></div>`;
}

function renderModels() {
  if (!page.models.length) {
    $("#model-list").innerHTML = `<div class="empty">日历为空，请先新增模型版本。</div>`;
    return;
  }
  $("#model-list").innerHTML = page.models.map((model) => {
    const capabilities = (model.capabilities || []).map((capability) => capTags([capability])).join("");
    const decommission = model.status === "retired"
      ? `<span class="small-muted">已下线</span>`
      : `<button class="button small danger" data-action="decommission" data-id="${esc(model.id)}">下线</button>`;
    return `
      <article class="model-card ${esc(model.status)}">
        <div class="model-name">
          <strong>${esc(model.name)}</strong>
          <small>${esc(model.id)} · ${esc(model.provider || "未填写供应商")} ${statusChip(model.status, modelStatusLabels[model.status])}</small>
        </div>
        <label class="model-date">退役日期
          <input type="date" value="${esc(model.retirement_date)}" data-model-date="${esc(model.id)}">
        </label>
        <div class="model-caps">${capabilities || '<span class="small-muted">未声明</span>'}</div>
        <div class="model-caps">${model.mock ? `<span class="cap">mock:${esc(model.mock.status || "ok")}</span>${capTags(model.mock.unknown_capabilities || []).replaceAll('class="cap"', 'class="cap" style="background:var(--red-soft);color:var(--red)"')}` : '<span class="small-muted">标准探测</span>'}</div>
        <div class="model-actions">
          <button class="button small" data-action="edit-model" data-id="${esc(model.id)}">编辑</button>
          ${decommission}
          <button class="button small" data-action="delete-model" data-id="${esc(model.id)}">删除</button>
        </div>
      </article>`;
  }).join("");
}

function openModelDialog(model = null) {
  page.editingModel = model;
  $("#model-dialog-title").textContent = model ? "编辑模型版本" : "新增模型版本";
  const form = $("#model-form");
  form.reset();
  form.elements.id.value = model?.id || "";
  form.elements.id.disabled = Boolean(model);
  form.elements.name.value = model?.name || "";
  form.elements.provider.value = model?.provider || "";
  form.elements.family.value = model?.family || "";
  form.elements.retirement_date.value = model?.retirement_date || "";
  form.elements.status.value = model?.status || "active";
  form.elements.capabilities.value = (model?.capabilities || []).join(", ");
  form.elements.mock_status.value = model?.mock?.status || "";
  form.elements.mock_unknown.value = (model?.mock?.unknown_capabilities || []).join(", ");
  $("#model-dialog").showModal();
}

function openDependencyDialog(dependency = null) {
  page.editingDependency = dependency;
  $("#dependency-dialog-title").textContent = dependency ? "编辑依赖" : "新增依赖";
  const form = $("#dependency-form");
  form.reset();
  fillModelSelect(form.elements.model_id, dependency?.model_id);
  fillModelSelect(form.elements.target_model_id, dependency?.target_model_id);
  form.elements.kind.value = dependency?.kind || "prompt";
  form.elements.name.value = dependency?.name || "";
  form.elements.required_capabilities.value = (dependency?.required_capabilities || []).join(", ");
  form.elements.description.value = dependency?.description || "";
  $("#dependency-dialog").showModal();
}

function fillModelSelect(select, selected) {
  select.innerHTML = page.models.map((model) => `<option value="${esc(model.id)}" ${model.id === selected ? "selected" : ""}>${esc(model.name)} (${esc(model.id)})</option>`).join("");
}

function modelName(id) {
  return page.models.find((model) => model.id === id)?.name || id || "未知模型";
}

function renderGaps() {
  const report = page.gaps;
  const summary = report?.summary || {};
  const parts = [
    ["ready", "已验证", summary.ready || 0],
    ["unmigrated", "未迁移", summary.unmigrated || 0],
    ["unverified", "待验证", summary.unverified || 0],
    ["missing_capability", "缺能力", summary.missing_capability || 0],
    ["unknown_capability", "能力未知", summary.unknown_capability || 0],
    ["unknown_target", "目标未知", summary.unknown_target || 0],
  ];
  $("#gap-summary").innerHTML = parts.map(([status, label, count]) =>
    `<span class="summary-chip">${statusChip(status, label)} <b>${count}</b></span>`
  ).join("");
  if (!report?.items?.length) {
    $("#gap-body").innerHTML = `<tr><td colspan="4"><div class="empty">暂无依赖缺口。</div></td></tr>`;
    return;
  }
  $("#gap-body").innerHTML = report.items.map((item) => {
    const compatibility = item.compatibility || {};
    const checks = (compatibility.checks || []).map((check) =>
      `${esc(check.capability)}:${esc(check.state)}`
    ).join(" · ");
    const reasons = (item.reasons || []).map((reason) => `<li>${esc(reason)}</li>`).join("");
    return `
      <tr>
        <td>
          <strong>${esc(item.name)}</strong>
          <div class="small-muted">${esc(kindLabels[item.kind] || item.kind)} · ${esc(item.dependency_id)}</div>
        </td>
        <td>
          <div class="path">${esc(modelName(item.old_model_id))} <span class="arrow">→</span> ${esc(modelName(item.target_model_id))}</div>
          <div class="small-muted">退役日 ${esc(item.retirement_date || "未设置")}${item.days_to_retirement < 0 ? ` · 逾期 ${Math.abs(item.days_to_retirement)} 天` : ` · 剩余 ${item.days_to_retirement} 天`}</div>
        </td>
        <td>
          ${statusChip(item.status, dependencyStatusLabels[item.status] || item.status)}
          <div class="small-muted">${statusChip(compatibility.state, compatibilityLabels[compatibility.state] || compatibility.state)}</div>
        </td>
        <td>
          <div class="small-muted">${esc(checks || "无能力要求")}</div>
          ${reasons ? `<ul class="reason-list">${reasons}</ul>` : ""}
        </td>
      </tr>`;
  }).join("");
}

function renderDependencies() {
  if (!page.dependencies.length) {
    $("#dependency-body").innerHTML = `<tr><td colspan="6"><div class="empty">尚未登记依赖。</div></td></tr>`;
    return;
  }
  $("#dependency-body").innerHTML = page.dependencies.map((dependency) => `
    <tr>
      <td>${statusChip(dependency.kind, kindLabels[dependency.kind] || dependency.kind)}</td>
      <td>
        <strong>${esc(dependency.name)}</strong>
        <div class="small-muted">${esc(dependency.description || dependency.id)}</div>
      </td>
      <td>
        <div class="path">${esc(modelName(dependency.model_id))} <span class="arrow">→</span> ${esc(modelName(dependency.target_model_id))}</div>
        <div class="small-muted">${esc(dependency.id)}</div>
      </td>
      <td>${capTags(dependency.required_capabilities || [])}</td>
      <td>${statusChip(dependency.migration_state, dependency.migration_state === "migrated" ? "已迁移" : "未迁移")}</td>
      <td>
        <button class="button small" data-action="edit-dependency" data-id="${esc(dependency.id)}">编辑</button>
        <button class="button small" data-action="delete-dependency" data-id="${esc(dependency.id)}">删除</button>
      </td>
    </tr>`).join("");
}

function renderBatches() {
  if (!page.batches.length) {
    $("#batch-list").innerHTML = `<div class="empty">还没有迁移批次。选择同一组依赖创建批次。</div>`;
    return;
  }
  $("#batch-list").innerHTML = page.batches.map((batch) => {
    const actions = [];
    if (batch.state === "draft" || batch.state === "rolled_back") {
      actions.push(actionButton("start", batch.id, "启动迁移", "primary"));
    }
    if (batch.state === "running") {
      actions.push(actionButton("pause", batch.id, "暂停"));
      actions.push(actionButton("verify", batch.id, "下线前验证", "primary"));
    }
    if (batch.state === "paused") {
      actions.push(actionButton("resume", batch.id, "继续"));
      actions.push(actionButton("verify", batch.id, "验证"));
    }
    if (["running", "paused", "verified"].includes(batch.state)) {
      actions.push(actionButton("rollback", batch.id, "回滚", "danger"));
    }
    return `
      <article class="batch-card">
        <div class="batch-top">
          <div>
            <strong>${esc(batch.name)}</strong>
            <div class="batch-meta">${esc(modelName(batch.from_model_id))} → ${esc(modelName(batch.to_model_id))}</div>
            <div class="batch-meta">${batch.dependency_ids.length} 个依赖 · 基线旧值已保留 · ${formatTime(batch.updated_at)}</div>
          </div>
          ${statusChip(batch.state, batchStatusLabels[batch.state] || batch.state)}
        </div>
        <div class="batch-actions">${actions.join("")}</div>
      </article>`;
  }).join("");
}

function actionButton(action, id, label, variant = "") {
  return `<button class="button small ${variant}" data-action="${action}" data-id="${esc(id)}">${label}</button>`;
}

function renderSelectors() {
  const probe = $("#probe-model");
  const route = $("#route-dependency");
  const previousProbe = probe.value;
  const previousRoute = route.value;
  probe.innerHTML = page.models.map((model) => `<option value="${esc(model.id)}">${esc(model.name)} (${esc(model.id)})</option>`).join("");
  route.innerHTML = page.dependencies.map((dependency) => `<option value="${esc(dependency.id)}">${esc(dependency.name)} [${esc(dependency.migration_state)}]</option>`).join("");
  if (page.models.some((model) => model.id === previousProbe)) probe.value = previousProbe;
  if (page.dependencies.some((dependency) => dependency.id === previousRoute)) route.value = previousRoute;

  const from = $("#batch-form").elements.from_model_id;
  const to = $("#batch-form").elements.to_model_id;
  const previousFrom = from.value;
  const previousTo = to.value;
  fillModelSelect(from, previousFrom);
  fillModelSelect(to, previousTo);
}

function renderSnapshots() {
  if (!page.snapshots.length) {
    $("#snapshot-list").innerHTML = `<li class="empty">还没有快照。模拟缺口或执行迁移后会生成 JSON 文件。</li>`;
    return;
  }
  const kindLabels = {
    gap: "缺口模拟",
    migration_batch: "迁移批次",
    model: "模型维护",
    dependency: "依赖维护",
    model_decommission: "模型下线",
  };
  $("#snapshot-list").innerHTML = page.snapshots.slice(0, 12).map((snapshot) => `
    <li class="snapshot-item">
      <div>
        <strong>${esc(kindLabels[snapshot.kind] || snapshot.kind)}</strong>
        <small>${esc(snapshot.subject)} · ${formatTime(snapshot.created_at)}</small>
      </div>
      <a href="/api/snapshots/${encodeURIComponent(snapshot.id)}" target="_blank" rel="noopener">JSON ↗</a>
    </li>`).join("");
}

async function saveModel(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const fields = form.elements;
  const mockStatus = fields.mock_status.value;
  const mockUnknown = splitList(fields.mock_unknown.value);
  const body = {
    name: fields.name.value,
    provider: fields.provider.value,
    family: fields.family.value,
    retirement_date: fields.retirement_date.value,
    status: fields.status.value,
    capabilities: splitList(fields.capabilities.value),
  };
  if (page.editingModel) {
    body.clear_mock = !mockStatus && !mockUnknown.length;
  }
  if (mockStatus || mockUnknown.length) {
    body.mock = { status: mockStatus || "ok", unknown_capabilities: mockUnknown };
  }
  try {
    if (page.editingModel) {
      await api(`/api/models/${encodeURIComponent(page.editingModel.id)}`, { method: "PUT", body });
    } else {
      if (fields.id.value.trim()) body.id = fields.id.value.trim();
      await api("/api/models", { method: "POST", body });
    }
    $("#model-dialog").close();
    toast("模型日历已保存");
    await loadAll();
  } catch (error) {
    toast(error.message, true);
  }
}

async function saveDependency(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const fields = form.elements;
  const body = {
    kind: fields.kind.value,
    name: fields.name.value,
    description: fields.description.value,
    model_id: fields.model_id.value,
    target_model_id: fields.target_model_id.value,
    required_capabilities: splitList(fields.required_capabilities.value),
  };
  try {
    if (page.editingDependency) {
      await api(`/api/dependencies/${encodeURIComponent(page.editingDependency.id)}`, { method: "PUT", body });
    } else {
      await api("/api/dependencies", { method: "POST", body });
    }
    $("#dependency-dialog").close();
    toast("依赖已保存，缺口已重新计算");
    await loadAll();
  } catch (error) {
    toast(error.message, true);
  }
}

function openBatchDialog() {
  const form = $("#batch-form");
  form.reset();
  fillModelSelect(form.elements.from_model_id, page.models[0]?.id);
  fillModelSelect(form.elements.to_model_id, page.models[1]?.id);
  renderBatchDependencyOptions();
  $("#batch-dialog").showModal();
}

function renderBatchDependencyOptions() {
  const form = $("#batch-form");
  const from = form.elements.from_model_id.value;
  const to = form.elements.to_model_id.value;
  const candidates = page.dependencies.filter((dependency) =>
    dependency.model_id === from &&
    dependency.target_model_id === to &&
    dependency.migration_state !== "migrated" &&
    !dependency.batch_id
  );
  $("#batch-dependency-options").innerHTML = candidates.length
    ? candidates.map((dependency) => `
        <label>
          <input type="checkbox" name="dependency_ids" value="${esc(dependency.id)}" checked>
          <span><b>${esc(dependency.name)}</b> <span class="small-muted">${esc(kindLabels[dependency.kind] || dependency.kind)} · ${esc(dependency.id)}</span></span>
        </label>`).join("")
    : `<div class="empty">这组起止模型没有可迁移依赖。</div>`;
}

async function saveBatch(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const ids = [...form.querySelectorAll('input[name="dependency_ids"]:checked')].map((input) => input.value);
  try {
    await api("/api/batches", {
      method: "POST",
      body: {
        name: form.elements.name.value,
        from_model_id: form.elements.from_model_id.value,
        to_model_id: form.elements.to_model_id.value,
        dependency_ids: ids,
      },
    });
    $("#batch-dialog").close();
    toast("迁移批次已创建，并保留依赖旧值快照");
    await loadAll();
  } catch (error) {
    toast(error.message, true);
  }
}

async function handleAction(action, id) {
  try {
    if (action === "edit-model") {
      openModelDialog(page.models.find((model) => model.id === id));
      return;
    }
    if (action === "edit-dependency") {
      openDependencyDialog(page.dependencies.find((dependency) => dependency.id === id));
      return;
    }
    if (action === "delete-model") {
      if (!confirm("删除这个模型日历项？被依赖或批次引用时会被拒绝。")) return;
      await api(`/api/models/${encodeURIComponent(id)}`, { method: "DELETE" });
    } else if (action === "decommission") {
      if (!confirm("确认让旧模型下线？系统会校验所有依赖已迁移且批次已验证。")) return;
      await api(`/api/models/${encodeURIComponent(id)}/decommission`, { method: "POST" });
    } else if (action === "delete-dependency") {
      if (!confirm("删除这个依赖？属于迁移批次时会被拒绝。")) return;
      await api(`/api/dependencies/${encodeURIComponent(id)}`, { method: "DELETE" });
    } else {
      const messages = {
        start: "启动迁移会先探测全部目标能力，未知能力将阻断批次。",
        pause: "暂停迁移批次？已迁移依赖仍由目标模型服务。",
        resume: "继续迁移批次？系统会重新校验能力。",
        rollback: "回滚会恢复批次创建时保留的旧模型值。",
        verify: "验证迁移能力，通过后才允许旧模型下线。",
      };
      if (!confirm(messages[action] || "执行操作？")) return;
      await api(`/api/batches/${encodeURIComponent(id)}/${action}`, { method: "POST" });
    }
    toast("操作完成，状态与快照已更新");
    await loadAll();
  } catch (error) {
    toast(error.message, true);
  }
}

async function simulateGapSnapshot() {
  const asOf = $("#simulate-date").value || today();
  try {
    const report = await api("/api/gaps/simulate", { method: "POST", body: { as_of: asOf } });
    page.gaps = report;
    toast(`缺口模拟完成：${report.summary.blocking} 个阻断项，已写入 JSON 快照 ${report.snapshot_id}`);
    await loadAll();
  } catch (error) {
    toast(error.message, true);
  }
}

async function runProbe() {
  const modelID = $("#probe-model").value;
  const capabilities = splitList($("#probe-caps").value);
  const query = new URLSearchParams({ model_id: modelID });
  if (capabilities.length) query.set("capabilities", capabilities.join(","));
  try {
    const result = await api(`/api/probe?${query}`);
    $("#probe-output").textContent = JSON.stringify(result, null, 2);
  } catch (error) {
    $("#probe-output").textContent = error.message;
    toast(error.message, true);
  }
}

async function runRouteCheck() {
  const dependencyID = $("#route-dependency").value;
  try {
    const result = await api(`/api/route?${new URLSearchParams({ dependency_id: dependencyID })}`);
    $("#route-output").textContent = JSON.stringify(result, null, 2);
  } catch (error) {
    $("#route-output").textContent = error.message;
    toast(error.message, true);
  }
}

function bindEvents() {
  $("#new-model-btn").addEventListener("click", () => openModelDialog());
  $("#new-dependency-btn").addEventListener("click", () => openDependencyDialog());
  $("#new-batch-btn").addEventListener("click", openBatchDialog);
  $("#simulate-btn").addEventListener("click", simulateGapSnapshot);
  $("#probe-btn").addEventListener("click", runProbe);
  $("#route-btn").addEventListener("click", runRouteCheck);
  $("#model-form").addEventListener("submit", saveModel);
  $("#dependency-form").addEventListener("submit", saveDependency);
  $("#batch-form").addEventListener("submit", saveBatch);

  ["from_model_id", "to_model_id"].forEach((name) => {
    $("#batch-form").elements[name].addEventListener("change", renderBatchDependencyOptions);
  });
  document.querySelectorAll("[data-close]").forEach((button) => {
    button.addEventListener("click", () => button.closest("dialog")?.close());
  });
  document.addEventListener("click", (event) => {
    const button = event.target.closest("[data-action]");
    if (button) handleAction(button.dataset.action, button.dataset.id);
  });
  document.addEventListener("change", async (event) => {
    const input = event.target.closest("[data-model-date]");
    if (!input) return;
    try {
      await api(`/api/models/${encodeURIComponent(input.dataset.modelDate)}`, {
        method: "PUT",
        body: { retirement_date: input.value },
      });
      toast("退役日期已更新");
      await loadAll();
    } catch (error) {
      toast(error.message, true);
    }
  });
}

document.addEventListener("DOMContentLoaded", async () => {
  const dateInput = $("#simulate-date");
  dateInput.value = today();
  dateInput.max = "";
  bindEvents();
  try {
    await loadAll();
  } catch (error) {
    toast(`加载失败：${error.message}`, true);
  }
});




