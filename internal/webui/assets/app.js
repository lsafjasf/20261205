"use strict";

const state = {
  catalog: null,
  workspace: null,
  activeRegion: null,
  busy: false,
  pendingVersion: null,
  toastTimer: 0,
};

const elements = {
  versionSelect: document.querySelector("#version-select"),
  recognizeButton: document.querySelector("#recognize-button"),
  serviceStatus: document.querySelector("#service-status"),
  imageTitle: document.querySelector("#image-title"),
  imageID: document.querySelector("#image-id"),
  versionNote: document.querySelector("#version-note"),
  dimensions: document.querySelector("#image-dimensions"),
  run: document.querySelector("#recognition-run"),
  image: document.querySelector("#original-image"),
  stage: document.querySelector("#image-stage"),
  layer: document.querySelector("#region-layer"),
  loading: document.querySelector("#loading-mask"),
  pointerCoordinate: document.querySelector("#pointer-coordinate"),
  stats: document.querySelector("#stats"),
  list: document.querySelector("#region-list"),
  notice: document.querySelector("#global-notice"),
  toast: document.querySelector("#toast"),
  versionDialog: document.querySelector("#version-dialog"),
  versionDialogCopy: document.querySelector("#version-dialog-copy"),
  cancelVersion: document.querySelector("#cancel-version"),
  confirmVersion: document.querySelector("#confirm-version"),
};

function node(tag, className, text) {
  const element = document.createElement(tag);
  if (className) {
    element.className = className;
  }
  if (text !== undefined) {
    element.textContent = text;
  }
  return element;
}

function showToast(message, isError = false) {
  window.clearTimeout(state.toastTimer);
  elements.toast.textContent = message;
  elements.toast.classList.toggle("is-error", isError);
  elements.toast.hidden = false;
  state.toastTimer = window.setTimeout(() => {
    elements.toast.hidden = true;
  }, 5200);
}

function showBanner(message) {
  elements.notice.textContent = message;
  elements.notice.hidden = false;
}

async function readJSON(response) {
  const body = await response.json().catch(() => null);
  if (!response.ok) {
    const error = new Error(body?.error?.message || `请求失败 (${response.status})`);
    error.status = response.status;
    error.body = body;
    throw error;
  }
  return body;
}

async function requestJSON(url, options = {}) {
  const response = await fetch(url, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers || {}),
    },
  });
  return readJSON(response);
}

async function checkHealth() {
  elements.serviceStatus.className = "status-pill is-checking";
  elements.serviceStatus.querySelector("span:last-child").textContent = "服务检查中";
  try {
    const response = await fetch("/api/health", { headers: { Accept: "application/json" } });
    const health = await response.json();
    const ok = health.status === "ok";
    elements.serviceStatus.className = `status-pill ${ok ? "is-ok" : "is-bad"}`;
    elements.serviceStatus.querySelector("span:last-child").textContent = ok
      ? "服务可核验"
      : "服务异常";
  } catch {
    elements.serviceStatus.className = "status-pill is-bad";
    elements.serviceStatus.querySelector("span:last-child").textContent = "服务离线";
  }
}

function activeImageID() {
  return state.workspace?.image?.id || state.catalog?.images?.[0]?.id;
}

function setBusy(value) {
  state.busy = value;
  elements.recognizeButton.disabled = value;
  elements.versionSelect.disabled = value;
  elements.stage.setAttribute("aria-busy", String(value));
  for (const button of elements.list.querySelectorAll("button")) {
    button.disabled = value || button.dataset.permanentDisabled === "true";
  }
}

async function loadCatalog() {
  state.catalog = await requestJSON("/api/catalog");
}

function populateVersions(workspace) {
  const image = state.catalog.images.find((item) => item.id === workspace.image.id);
  elements.versionSelect.replaceChildren();
  if (!image) {
    return;
  }
  for (const version of image.versions) {
    const option = document.createElement("option");
    option.value = version.name;
    option.textContent = `${version.name} · ${version.label}`;
    option.title = version.note;
    elements.versionSelect.append(option);
  }
  elements.versionSelect.value = workspace.image.version;
}

async function loadWorkspace() {
  const imageID = activeImageID();
  if (!imageID) {
    throw new Error("服务未提供图片");
  }
  const workspace = await requestJSON(`/api/images/${encodeURIComponent(imageID)}`);
  applyWorkspace(workspace);
}

function applyWorkspace(workspace) {
  const previousImageURL = elements.image.getAttribute("src");
  const previousVersion = state.workspace?.image?.version;
  state.workspace = workspace;
  if (previousVersion && previousVersion !== workspace.image.version) {
    state.activeRegion = null;
  }
  elements.imageTitle.textContent = workspace.image.title;
  elements.imageID.textContent = `${workspace.image.id} / ${workspace.image.version}`;
  elements.versionNote.textContent = workspace.image.versionNote;
  elements.dimensions.textContent = `原图 ${workspace.image.width} × ${workspace.image.height} px`;
  elements.run.textContent = `第 ${workspace.recognition.run} 轮 · 检出 ${workspace.recognition.detected}`;
  populateVersions(workspace);
  renderStats(workspace.stats);
  renderRegions(workspace);

  if (previousImageURL !== workspace.image.imageUrl) {
    elements.loading.classList.remove("is-hidden");
    elements.image.onload = () => elements.loading.classList.add("is-hidden");
    elements.image.onerror = () => {
      elements.loading.classList.remove("is-hidden");
      elements.loading.querySelector("span").textContent = "原图加载失败";
    };
    elements.image.src = workspace.image.imageUrl;
    if (elements.image.complete) {
      elements.loading.classList.add("is-hidden");
    }
  } else {
    elements.loading.classList.add("is-hidden");
  }
  setBusy(false);
}

function renderStats(stats) {
  const entries = [
    ["总区域", stats.total, ""],
    ["待确认", stats.pending, "is-pending"],
    ["已确认", stats.confirmed, "is-confirmed"],
    ["已删除", stats.deleted, "is-deleted"],
  ];
  elements.stats.replaceChildren();
  for (const [label, value, className] of entries) {
    const card = node("div", `stat ${className}`.trim());
    card.append(node("span", "stat-value", String(value)), node("span", "stat-label", label));
    elements.stats.append(card);
  }
}

const STATUS_LABEL = {
  pending: "待确认",
  confirmed: "已确认",
  deleted: "已删除",
};

function regionClass(region, base) {
  return [base, `is-${region.status}`, region.textSupplemented ? "is-supplemented" : ""]
    .filter(Boolean)
    .join(" ");
}

function renderRegions(workspace) {
  elements.layer.replaceChildren();
  elements.list.replaceChildren();
  const { width, height } = workspace.image;
  workspace.regions.forEach((region, index) => {
    if (region.status !== "deleted") {
      renderOverlay(region, index + 1, width, height);
    }
    renderCard(region, index + 1);
  });
  if (workspace.regions.length === 0) {
    elements.list.append(node("div", "empty-state", "当前没有可核对区域。"));
  }
  if (state.activeRegion) {
    selectRegion(state.activeRegion, false);
  }
}

function renderOverlay(region, number, imageWidth, imageHeight) {
  const box = node("div", regionClass(region, "region-box"));
  box.dataset.regionId = region.id;
  box.tabIndex = 0;
  box.setAttribute("role", "button");
  box.setAttribute("aria-label", `区域 ${number}：${region.label}。${region.text}`);
  box.style.left = `${(region.bbox.x / imageWidth) * 100}%`;
  box.style.top = `${(region.bbox.y / imageHeight) * 100}%`;
  box.style.width = `${(region.bbox.width / imageWidth) * 100}%`;
  box.style.height = `${(region.bbox.height / imageHeight) * 100}%`;

  const chip = node("span", "region-chip");
  chip.append(
    node("span", "region-chip-index", String(number).padStart(2, "0")),
    node("span", "region-chip-label", region.label),
  );
  box.append(chip, node("span", "region-caption", region.text));
  elements.layer.append(box);
}

function renderCard(region, number) {
  const card = node("article", regionClass(region, "region-card"));
  card.dataset.regionId = region.id;

  const head = node("div", "region-card-head");
  const identity = node("div", "region-identity");
  identity.append(
    node("span", "region-number", String(number).padStart(2, "0")),
    node("h3", "region-label", region.label),
  );
  head.append(identity, node("span", "region-status", STATUS_LABEL[region.status] || region.status));

  const confidence = `${Math.round(region.confidence * 100)}%`;
  const supplement = region.textSupplemented ? " · 人工补充" : "";
  const coordinates = node(
    "p",
    "region-coordinates",
    `原图坐标 (${region.bbox.x}, ${region.bbox.y}) · ${region.bbox.width} × ${region.bbox.height} px · 置信 ${confidence}${supplement}`,
  );

  const textarea = node("textarea", "region-textarea");
  textarea.value = region.text;
  textarea.disabled = region.status === "deleted";
  textarea.dataset.regionId = region.id;
  textarea.setAttribute("aria-label", `编辑「${region.label}」的说明文字`);
  if (region.status === "deleted") {
    textarea.title = "区域已删除，恢复后可继续编辑。";
  }

  const actions = node("div", "region-actions");
  if (region.status === "deleted") {
    actions.append(actionButton("恢复区域", "restore", "is-restore"));
  } else {
    actions.append(actionButton("保存补充", "edit"));
    if (region.status === "confirmed") {
      const confirmed = actionButton("已确认", "confirm", "is-confirm", true);
      confirmed.dataset.permanentDisabled = "true";
      actions.append(confirmed);
    } else {
      actions.append(actionButton("确认无误", "confirm", "is-confirm"));
    }
    actions.append(actionButton("删除", "delete", "is-delete"));
  }
  card.append(head, coordinates, textarea, actions);
  elements.list.append(card);
}

function actionButton(label, action, className = "", disabled = false) {
  const button = node("button", `mini-button ${className}`.trim(), label);
  button.type = "button";
  button.dataset.action = action;
  button.disabled = disabled;
  return button;
}

function selectRegion(regionID, scroll = true) {
  state.activeRegion = regionID;
  for (const element of elements.layer.querySelectorAll(".region-box")) {
    element.classList.toggle("is-active", element.dataset.regionId === regionID);
  }
  for (const element of elements.list.querySelectorAll(".region-card")) {
    const active = element.dataset.regionId === regionID;
    element.classList.toggle("is-active", active);
    if (active && scroll) {
      element.scrollIntoView({ behavior: "smooth", block: "nearest" });
    }
  }
}

function setupPointerCoordinates() {
  const lineX = node("div", "pointer-x");
  const lineY = node("div", "pointer-y");
  elements.stage.append(lineX, lineY);
  elements.stage.addEventListener("pointermove", (event) => {
    if (!state.workspace) {
      return;
    }
    const rect = elements.stage.getBoundingClientRect();
    const ratioX = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width));
    const ratioY = Math.min(1, Math.max(0, (event.clientY - rect.top) / rect.height));
    const x = Math.round(ratioX * state.workspace.image.width);
    const y = Math.round(ratioY * state.workspace.image.height);
    elements.pointerCoordinate.textContent = `指针坐标  X ${x} px · Y ${y} px`;
    lineX.style.left = `${ratioX * 100}%`;
    lineY.style.top = `${ratioY * 100}%`;
  });
  elements.stage.addEventListener("pointerleave", () => {
    elements.pointerCoordinate.textContent = "指针坐标  移入原图查看";
  });
}

async function mutateRegion(regionID, action) {
  if (state.busy || !state.workspace) {
    return;
  }
  const card = [...elements.list.querySelectorAll(".region-card")].find(
    (item) => item.dataset.regionId === regionID,
  );
  const textarea = card?.querySelector("textarea");
  selectRegion(regionID, false);
  setBusy(true);
  try {
    const body = {
      baseVersion: state.workspace.image.version,
      action,
    };
    if (action === "edit" || action === "confirm") {
      body.text = textarea?.value ?? "";
    }
    const result = await requestJSON(
      `/api/images/${encodeURIComponent(state.workspace.image.id)}/regions/${encodeURIComponent(regionID)}`,
      { method: "PATCH", body: JSON.stringify(body) },
    );
    applyWorkspace(result.workspace);
    selectRegion(regionID, false);
    showToast(result.notice || "区域状态已更新。");
  } catch (error) {
    await handleActionError(error);
  } finally {
    setBusy(false);
  }
}

async function recognize() {
  if (state.busy || !state.workspace) {
    return;
  }
  setBusy(true);
  try {
    const result = await requestJSON(
      `/api/images/${encodeURIComponent(state.workspace.image.id)}/recognize`,
      {
        method: "POST",
        body: JSON.stringify({ baseVersion: state.workspace.image.version }),
      },
    );
    applyWorkspace(result.workspace);
    showToast(result.notice || "重新识别完成。");
  } catch (error) {
    await handleActionError(error);
  } finally {
    setBusy(false);
  }
}

async function switchVersion(targetVersion) {
  if (state.busy || !state.workspace) {
    return;
  }
  setBusy(true);
  try {
    const result = await requestJSON(
      `/api/images/${encodeURIComponent(state.workspace.image.id)}/version`,
      {
        method: "POST",
        body: JSON.stringify({
          baseVersion: state.workspace.image.version,
          version: targetVersion,
        }),
      },
    );
    applyWorkspace(result.workspace);
    showBanner(result.notice);
    showToast(result.notice);
  } catch (error) {
    await handleActionError(error);
    if (state.workspace) {
      elements.versionSelect.value = state.workspace.image.version;
    }
  } finally {
    setBusy(false);
  }
}

async function handleActionError(error) {
  const code = error.body?.error?.code;
  if (error.status === 409 || code === "region_not_found" || code === "invalid_region_state") {
    const current = error.body?.error?.currentVersion;
    const suffix = current ? `当前版本为 ${current}，页面已重新加载。` : "页面已重新加载当前状态。";
    showBanner(`${error.message} ${suffix}`);
    try {
      await loadWorkspace();
    } catch (reloadError) {
      showBanner(reloadError.message);
    }
    return;
  }
  showToast(error.message, true);
}

function openVersionDialog() {
  if (!state.workspace) {
    return;
  }
  const target = elements.versionSelect.value;
  if (target === state.workspace.image.version) {
    return;
  }
  state.pendingVersion = target;
  const manual = state.workspace.regions.filter(
    (region) => region.status === "confirmed" || region.status === "deleted" || region.textSupplemented,
  ).length;
  elements.versionDialogCopy.textContent =
    `将从 ${state.workspace.image.version} 切换到 ${target}。当前版本存在 ${manual} 个人工处理区域，切换后其引用永久失效。`;
  elements.versionDialog.showModal();
}

function cancelVersionDialog() {
  state.pendingVersion = null;
  if (state.workspace) {
    elements.versionSelect.value = state.workspace.image.version;
  }
  if (elements.versionDialog.open) {
    elements.versionDialog.close();
  }
}

function bindEvents() {
  elements.versionSelect.addEventListener("change", openVersionDialog);
  elements.recognizeButton.addEventListener("click", recognize);
  elements.cancelVersion.addEventListener("click", cancelVersionDialog);
  elements.versionDialog.addEventListener("cancel", cancelVersionDialog);
  elements.confirmVersion.addEventListener("click", () => {
    const target = state.pendingVersion;
    state.pendingVersion = null;
    elements.versionDialog.close();
    if (target) {
      switchVersion(target);
    }
  });

  elements.list.addEventListener("click", (event) => {
    const actionButton = event.target.closest("button[data-action]");
    if (actionButton) {
      const card = actionButton.closest(".region-card");
      if (card) {
        mutateRegion(card.dataset.regionId, actionButton.dataset.action);
      }
      return;
    }
    if (event.target.closest("textarea, button")) {
      return;
    }
    const card = event.target.closest(".region-card");
    if (card) {
      selectRegion(card.dataset.regionId, false);
    }
  });

  elements.layer.addEventListener("click", (event) => {
    const box = event.target.closest(".region-box");
    if (box) {
      selectRegion(box.dataset.regionId, true);
    }
  });
  elements.layer.addEventListener("keydown", (event) => {
    if (event.key !== "Enter" && event.key !== " ") {
      return;
    }
    const box = event.target.closest(".region-box");
    if (box) {
      event.preventDefault();
      selectRegion(box.dataset.regionId, true);
    }
  });
}

async function init() {
  bindEvents();
  setupPointerCoordinates();
  try {
    await loadCatalog();
    await loadWorkspace();
  } catch (error) {
    elements.loading.querySelector("span").textContent = "加载失败";
    showBanner(error.message);
    return;
  }
  await checkHealth();
  window.setInterval(checkHealth, 30000);
}

init();
