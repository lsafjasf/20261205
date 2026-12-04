"use strict";

// 已处理事件 ID 集合：即使服务端或重连机制重复下发，
// 同一事件也只渲染、只朗读一次。
const seenEventIds = new Set();

const refs = {
  startBtn: document.getElementById("start-btn"),
  reconnectBtn: document.getElementById("reconnect-btn"),
  contrastBtn: document.getElementById("contrast-btn"),
  connectionStatus: document.getElementById("connection-status"),
  toolList: document.getElementById("tool-list"),
  alertRegion: document.getElementById("alert-region"),
  streamOutput: document.getElementById("stream-output"),
  streamSummary: document.getElementById("stream-summary"),
  structuredOutput: document.getElementById("structured-output"),
  citationList: document.getElementById("citation-list"),
};

let eventSource = null;
let errorTexts = null;

// ---------- 高对比模式 ----------
function applyContrast(enabled) {
  document.body.classList.toggle("high-contrast", enabled);
  refs.contrastBtn.setAttribute("aria-pressed", String(enabled));
  refs.contrastBtn.textContent = "高对比模式：" + (enabled ? "开" : "关");
  localStorage.setItem("a11y-high-contrast", enabled ? "on" : "off");
}

function initContrast() {
  const saved = localStorage.getItem("a11y-high-contrast");
  const prefersHighContrast =
    window.matchMedia &&
    window.matchMedia("(forced-colors: active)").matches;
  applyContrast(saved === "on" || (saved === null && prefersHighContrast));

  refs.contrastBtn.addEventListener("click", () => {
    const enabled = document.body.classList.contains("high-contrast");
    applyContrast(!enabled);
  });
}

// ---------- 连接状态：失败与等待明确区分 ----------
function setConnectionState(state, text) {
  refs.connectionStatus.dataset.state = state;
  refs.connectionStatus.textContent = text;
}

async function loadErrorTexts() {
  const response = await fetch("/api/errors");
  if (!response.ok) throw new Error("错误提示 mock 加载失败");
  errorTexts = await response.json();
}

async function loadCitations() {
  const response = await fetch("/api/citations");
  if (!response.ok) throw new Error("引用 mock 加载失败");
  const payload = await response.json();
  refs.citationList.replaceChildren();
  for (const cite of payload.citations) {
    const item = document.createElement("li");

    const link = document.createElement("a");
    link.href = cite.url;
    link.textContent = `引用 ${cite.index}：${cite.title}`;
    link.setAttribute("aria-label", `引用 ${cite.index}，${cite.title}，来源：${cite.source}`);

    const snippet = document.createElement("p");
    snippet.textContent = `${cite.source}。${cite.snippet}`;

    item.append(link, snippet);
    refs.citationList.appendChild(item);
  }
}

function connect() {
  if (eventSource) eventSource.close();

  setConnectionState("waiting", "等待中：正在建立连接…");
  refs.startBtn.disabled = true;
  refs.reconnectBtn.disabled = true;

  // EventSource 在重连时自动携带 Last-Event-ID，
  // 服务端据此跳过已发送事件，避免重复朗读。
  eventSource = new EventSource("/api/stream");

  eventSource.onopen = () => {
    setConnectionState("connected", "已连接：正在接收输出");
  };

  eventSource.onerror = () => {
    setConnectionState("error", "失败：连接中断，可点击重新连接");
    refs.alertRegion.textContent =
      (errorTexts && errorTexts.errors.stream_interrupted.message) ||
      "流式连接中断。";
    refs.reconnectBtn.disabled = false;
  };

  bindSSEEvent("stream", handleStreamEvent);
  bindSSEEvent("tool_status", handleToolStatus);
  bindSSEEvent("structured", handleStructured);
  bindSSEEvent("citations", () => loadCitations());
  bindSSEEvent("done", handleDone);
}

function bindSSEEvent(name, handler) {
  eventSource.addEventListener(name, (messageEvent) => {
    // 客户端最后一道去重防线：重复 ID 直接忽略，绝不二次朗读。
    if (seenEventIds.has(messageEvent.lastEventId)) return;
    seenEventIds.add(messageEvent.lastEventId);
    handler(JSON.parse(messageEvent.data));
  });
}

// ---------- 流式文本：仅追加节点，不重绘历史内容 ----------
function handleStreamEvent(data) {
  const paragraph = document.createElement("p");
  paragraph.textContent = data.text;
  refs.streamOutput.appendChild(paragraph);

  // 给读屏用户一条简短汇总，而不是逐字触发播报。
  const count = refs.streamOutput.querySelectorAll("p").length;
  refs.streamSummary.textContent = `已收到第 ${count} 段输出。`;
}

// ---------- 工具状态：等待与失败在样式、文本和 ARIA 上都不同 ----------
function handleToolStatus(data) {
  let item = document.getElementById(`tool-${data.toolId}`);
  if (!item) {
    item = document.createElement("li");
    item.id = `tool-${data.toolId}`;
    item.className = "tool-item";

    const name = document.createElement("span");
    name.className = "tool-name";
    item.append(name, document.createElement("br"));

    const status = document.createElement("span");
    status.className = "tool-status";
    item.append(status, document.createElement("br"));

    const message = document.createElement("span");
    message.className = "tool-message";
    item.append(message);

    refs.toolList.appendChild(item);
  }

  item.dataset.status = data.status;
  item.querySelector(".tool-name").textContent = data.toolName;

  const statusNode = item.querySelector(".tool-status");
  statusNode.dataset.status = data.status;
  statusNode.textContent = `状态：${data.label}`;

  const messageNode = item.querySelector(".tool-message");
  messageNode.textContent = data.message;

  if (data.status === "failed") {
    // 失败走 assertive 警报，确保与“等待中”明确区分。
    refs.alertRegion.textContent =
      `${data.toolName}${data.label}：${data.message}` +
      (data.hint ? ` 建议：${data.hint}` : "");
    item.setAttribute("role", "alert");
  } else if (data.status === "waiting") {
    item.removeAttribute("role");
    item.setAttribute("aria-label", `${data.toolName}等待中。${data.message}`);
  } else {
    item.removeAttribute("role");
    item.setAttribute("aria-label", `${data.toolName}${data.label}。${data.message}`);
  }
}

// ---------- 结构化输出：使用原生语义标签 ----------
function handleStructured(data) {
  if (data.semantic === "table") {
    const table = document.createElement("table");

    const caption = document.createElement("caption");
    caption.textContent = data.caption;
    table.appendChild(caption);

    const headRow = document.createElement("tr");
    for (const heading of data.headings) {
      const cell = document.createElement("th");
      cell.scope = "col";
      cell.textContent = heading;
      headRow.appendChild(cell);
    }
    const head = document.createElement("thead");
    head.appendChild(headRow);
    table.appendChild(head);

    const body = document.createElement("tbody");
    for (const row of data.rows) {
      const tr = document.createElement("tr");
      row.forEach((cellText, index) => {
        const cell = document.createElement("td");
        cell.textContent = cellText;
        if (index === 0) {
          cell.setAttribute("role", "rowheader");
          cell.scope = "row";
        }
        tr.appendChild(cell);
      });
      body.appendChild(tr);
    }
    table.appendChild(body);
    refs.structuredOutput.appendChild(table);
  }

  if (data.semantic === "dl") {
    const wrapper = document.createElement("section");
    wrapper.setAttribute("aria-label", data.caption);

    const heading = document.createElement("h3");
    heading.textContent = data.caption;
    const list = document.createElement("dl");

    for (const entry of data.terms) {
      const term = document.createElement("dt");
      term.textContent = entry.term;
      const desc = document.createElement("dd");
      desc.textContent = entry.desc;
      list.append(term, desc);
    }
    wrapper.append(heading, list);
    refs.structuredOutput.appendChild(wrapper);
  }
}

function handleDone(data) {
  setConnectionState("connected", "已完成：全部输出接收完毕");
  refs.streamSummary.textContent = `${data.message}，共处理 ${seenEventIds.size} 个事件，无重复播报。`;
  if (eventSource) {
    eventSource.close();
    eventSource = null;
  }
  refs.startBtn.disabled = false;
  refs.reconnectBtn.disabled = true;
}

async function init() {
  initContrast();
  try {
    await loadErrorTexts();
    await loadCitations();
  } catch (error) {
    refs.alertRegion.textContent = error.message;
  }

  refs.startBtn.addEventListener("click", connect);
  refs.reconnectBtn.addEventListener("click", connect);
}

init();
