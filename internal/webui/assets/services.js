"use strict";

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

function setRegistryStatus(status) {
  const pill = document.querySelector("#registry-status");
  const ok = status === "ok";
  pill.className = `status-pill ${ok ? "is-ok" : "is-bad"}`;
  pill.querySelector("span:last-child").textContent = ok ? "全部检查通过" : "存在异常检查";
}

function renderChecks(checks) {
  const container = document.querySelector("#checks");
  container.replaceChildren();
  for (const check of checks) {
    const card = node("article", `check-card ${check.status === "ok" ? "" : "is-failed"}`.trim());
    card.append(
      node("h3", "", check.name),
      node("p", "", `${check.status.toUpperCase()} · ${check.detail}`),
    );
    container.append(card);
  }
  const ok = checks.every((check) => check.status === "ok");
  document.querySelector("#registry-title").textContent = ok
    ? "所有服务检查通过"
    : "部分服务检查异常";
  setRegistryStatus(ok ? "ok" : "degraded");
}

function renderServices(services) {
  const container = document.querySelector("#service-list");
  container.replaceChildren();
  for (const service of services) {
    const row = node("div", "service-row");
    const info = node("div", "");
    info.append(
      node("h3", "", service.name),
      node("p", "", service.description),
      node("code", "", `${service.method} ${service.path}`),
    );
    row.append(
      node("span", "method-badge", service.method),
      info,
      node("span", `file-status ${service.status === "ok" ? "" : "is-bad"}`.trim(), service.status === "ok" ? "已核验" : "异常"),
    );
    container.append(row);
  }
}

function formatBytes(value) {
  if (value < 1024) {
    return `${value} B`;
  }
  if (value < 1024 * 1024) {
    return `${(value / 1024).toFixed(1)} KB`;
  }
  return `${(value / 1024 / 1024).toFixed(1)} MB`;
}

function renderStorage(storage) {
  const container = document.querySelector("#storage-files");
  container.replaceChildren();
  for (const file of storage.files) {
    const row = node("div", "storage-row");
    const details = node("div", "");
    details.append(
      node("h3", "", file.key),
      node("p", "", file.path),
      node("p", "", `${formatBytes(file.bytes)} · ${file.modifiedAt || "无修改时间"}`),
    );
    row.append(
      node("span", "method-badge", file.validJson ? "JSON OK" : "JSON BAD"),
      details,
      node("span", `file-status ${file.validJson ? "" : "is-bad"}`.trim(), file.validJson ? "可读取" : "损坏"),
    );
    container.append(row);
  }
}

async function loadRegistry() {
  const response = await fetch("/api/services", { headers: { Accept: "application/json" } });
  if (!response.ok) {
    throw new Error(`服务清单请求失败 (${response.status})`);
  }
  const registry = await response.json();
  document.querySelector("#registry-time").textContent =
    `生成于 ${new Date(registry.generatedAt).toLocaleString("zh-CN", { hour12: false })} · ` +
    `人工记录 ${registry.storage.reviewRecords} 条 · 失效归档 ${registry.storage.invalidationRecords} 条`;
  renderChecks(registry.checks);
  renderServices(registry.services);
  renderStorage(registry.storage);
}

loadRegistry().catch((error) => {
  document.querySelector("#registry-title").textContent = "服务核验失败";
  document.querySelector("#registry-time").textContent = error.message;
  setRegistryStatus("degraded");
});
