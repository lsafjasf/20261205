"use strict";

const $ = (selector) => document.querySelector(selector);
const state = {
  data: null,
  fetching: false,
  lastErrorAt: 0,
};

const clamp = (value, min, max) => Math.min(max, Math.max(min, value));
const escapeHTML = (value) => String(value ?? "")
  .replaceAll("&", "&amp;")
  .replaceAll("<", "&lt;")
  .replaceAll(">", "&gt;")
  .replaceAll('"', "&quot;")
  .replaceAll("'", "&#39;");

function number(value, digits = 1) {
  const parsed = Number(value);
  if (!Number.isFinite(parsed)) return "--";
  return parsed.toFixed(digits);
}

function duration(seconds) {
  const total = Math.max(0, Number(seconds) || 0);
  if (total < 60) return `${Math.round(total)} 秒`;
  const minutes = Math.floor(total / 60);
  const rest = Math.round(total % 60);
  return `${minutes} 分 ${rest} 秒`;
}

function levelName(level, ladder) {
  const stage = (ladder || []).find((item) => item.level === level);
  return stage ? stage.name : `L${level}`;
}

function updateClock() {
  const now = new Date();
  $("#clock").textContent = now.toLocaleTimeString("zh-CN", { hour12: false });
}

function setAPIConnected(connected) {
  const pill = $("#apiState");
  const label = $("#apiLabel");
  pill.classList.toggle("offline", !connected);
  label.textContent = connected ? "API 实时读取" : "API 连接中断";
}

function showToast(message, isError = false) {
  const toast = $("#toast");
  toast.textContent = message;
  toast.classList.toggle("error", isError);
  toast.classList.add("show");
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => toast.classList.remove("show"), 3200);
}

async function fetchStatus() {
  if (state.fetching) return;
  state.fetching = true;
  try {
    const response = await fetch("/api/status", { cache: "no-store" });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    state.data = await response.json();
    state.lastErrorAt = 0;
    setAPIConnected(true);
    render(state.data);
  } catch (error) {
    setAPIConnected(false);
    if (Date.now() - state.lastErrorAt > 15000) {
      showToast(`状态接口不可用：${error.message}`, true);
      state.lastErrorAt = Date.now();
    }
  } finally {
    state.fetching = false;
  }
}

function render(data) {
  const snap = data.snapshot;
  const stage = snap.stage;
  document.body.dataset.level = String(snap.level);
  $("#levelChip").textContent = `L${snap.level}`;
  $("#stageName").textContent = stage.name;
  $("#stageSummary").textContent = stage.summary;
  $("#duration").textContent = duration(snap.durationSeconds);
  $("#targetLevel").textContent = `L${snap.targetLevel} · ${levelName(snap.targetLevel, data.ladder)}`;
  $("#releasePct").textContent = `${snap.releasePct}%`;
  $("#capacityBar").style.width = `${clamp(snap.releasePct, 0, 100)}%`;
  $("#currentImpact").textContent = stage.userImpact;
  $("#mockMode").textContent = data.mock.label;
  $("#healthScore").textContent = number(snap.healthScore);
  $("#healthBar").style.width = `${clamp(snap.healthScore, 0, 100)}%`;
  $("#buildTag").textContent = `${data.build} · ${data.apiVersion}`;
  $("#archivePath").textContent = data.archivePath;
  renderMetrics(snap.observation);
  renderRecovery(snap, data);
  renderLadder(data.ladder, snap);
  renderTasks(snap.tasks);
  renderTimeline(snap.history);
  renderCurve(data.mock.curve, snap);
}

function renderMetrics(obs) {
  $("#mAvailability").textContent = number(obs.availabilityPct);
  $("#mToolError").textContent = number(obs.toolErrorRate);
  $("#mToolLatency").textContent = number(obs.toolLatencyP95Ms, 0);
  $("#mModelError").textContent = number(obs.modelErrorRate);
  $("#mContext").textContent = number(obs.contextUsagePct);
  $("#mGeneration").textContent = number(obs.generationErrorRate);

  const hot = {
    mAvailability: obs.availabilityPct < 70,
    mToolError: obs.toolErrorRate >= 25,
    mToolLatency: obs.toolLatencyP95Ms >= 1800,
    mModelError: obs.modelErrorRate >= 35,
    mContext: obs.contextUsagePct >= 90,
    mGeneration: obs.generationErrorRate >= 60,
  };
  for (const [id, active] of Object.entries(hot)) {
    $(`#${id}`).closest(".metric").classList.toggle("hot", active);
  }
}

function renderRecovery(snap, data) {
  const order = data.recoveryPolicy.recoveryOrder;
  const rail = $("#recoveryRail");
  const fragments = [];
  for (const level of order) {
    const isCurrent = level === snap.level;
    const isNext = snap.recovery.active && level === snap.recovery.nextLevel;
    const released = level > snap.level;
    const classes = ["recovery-step"];
    if (isCurrent) classes.push("current");
    if (isNext) classes.push("next");
    if (released) classes.push("released");
    fragments.push(`
      <div class="${classes.join(" ")}">
        <small>LEVEL ${level}</small>
        <strong>${escapeHTML(levelName(level, data.ladder))}</strong>
      </div>`);
    if (level !== order[order.length - 1]) fragments.push('<span class="rail-arrow">←</span>');
  }
  rail.innerHTML = fragments.join("");

  const note = $("#recoveryNote");
  const summary = $("#recoverySummary");
  const timer = $("#recoveryTimer");
  if (snap.recovery.active) {
    note.textContent = "恢复中 · 逆序放量";
    summary.textContent = `健康窗口已满足，先释放 L${snap.level} 容量，再进入 L${snap.recovery.nextLevel}；不会跨级回收。`;
    timer.textContent = snap.recovery.holdRemainingSec > 0
      ? `健康窗口剩余 ${snap.recovery.holdRemainingSec}s`
      : `容量 ${snap.releasePct}% · 每步 +${snap.recovery.releaseStepPct}%`;
  } else if (snap.level === 0) {
    note.textContent = "全能力在线";
    summary.textContent = data.recoveryPolicy.taskRule;
    timer.textContent = "容量 100%";
  } else {
    note.textContent = "等待恢复窗口";
    summary.textContent = "指标需连续改善并保持健康窗口，恢复只允许一次下降一级。";
    timer.textContent = `目标 L${snap.targetLevel}`;
  }
}

function renderLadder(ladder, snap) {
  const grid = $("#ladderGrid");
  const stages = ladder.filter((item) => item.level > 0);
  grid.innerHTML = stages.map((stage) => {
    const active = stage.level === snap.level ? "active" : "";
    const caps = stage.capabilities;
    return `
      <article class="ladder-card ${active}" data-level="${stage.level}">
        <div class="card-top">
          <span class="card-index">L${stage.level} · ${escapeHTML(stage.shortName)}</span>
          <span class="card-tier">${escapeHTML(stage.code)}</span>
        </div>
        <h3>${escapeHTML(stage.name)}</h3>
        <p>${escapeHTML(stage.summary)}</p>
        <div class="card-divider"></div>
        <span class="card-label">TRIGGER / 触发条件</span>
        <p class="card-text">${escapeHTML(stage.trigger)}</p>
        <div class="card-impact">
          <span>USER IMPACT / 用户影响</span>
          <p>${escapeHTML(stage.userImpact)}</p>
        </div>
        <div class="cap-row">
          <span class="cap ${caps.toolsEnabled ? "" : "none"}">工具 ${caps.toolsEnabled ? "ON" : "OFF"}</span>
          <span class="cap ${caps.primaryModel ? "" : "none"}">${caps.primaryModel ? "主模型" : "备用模型"}</span>
          <span class="cap ${caps.contextTokens ? "" : "none"}">${caps.contextTokens ? `${Math.round(caps.contextTokens / 1000)}k ctx` : "无 ctx"}</span>
          <span class="cap ${caps.generationEnabled ? "" : "none"}">生成 ${caps.generationEnabled ? "ON" : "OFF"}</span>
        </div>
      </article>`;
  }).join("");
}

function renderTasks(tasks) {
  const rows = $("#taskRows");
  const running = tasks.filter((task) => task.status === "running").length;
  $("#taskMeta").textContent = `${tasks.length} 个任务 · ${running} 运行中`;
  if (!tasks.length) {
    rows.innerHTML = '<tr><td colspan="3" class="empty">暂无运行中任务。</td></tr>';
    return;
  }
  rows.innerHTML = tasks.map((task) => `
    <tr>
      <td><strong>${escapeHTML(task.title)}</strong><small>${escapeHTML(task.id)}</small></td>
      <td><span class="task-level"><i></i>L${task.effectiveLevel} · ${escapeHTML(task.effectiveStage)}</span></td>
      <td><span class="status-tag ${escapeHTML(task.status)}">${escapeHTML(task.statusLabel)}</span></td>
    </tr>`).join("");
}

function renderTimeline(history) {
  const timeline = $("#timeline");
  if (!history || history.length === 0) {
    timeline.innerHTML = '<p class="empty">尚无迁移事件。启动故障演练后会生成逐级迁移审计。</p>';
    return;
  }
  timeline.innerHTML = history.slice(0, 12).map((event) => {
    const time = new Date(event.at).toLocaleTimeString("zh-CN", { hour12: false });
    const direction = event.direction === "release" ? "恢复放量" : "故障降级";
    return `
      <div class="timeline-item">
        <time>${escapeHTML(time)}</time>
        <div class="timeline-body">
          <strong>${escapeHTML(event.fromName)} <span>→</span> ${escapeHTML(event.toName)}</strong>
          <p>${escapeHTML(event.reason)}</p>
          <span class="direction ${escapeHTML(event.direction)}">${direction}</span>
        </div>
      </div>`;
  }).join("");
}

function renderCurve(curve, snap) {
  const points = (curve || []).slice(-72);
  const line = $("#curveLine");
  const area = $("#curveArea");
  const dot = $("#curveDot");
  const caption = $("#curveCaption");
  $("#curveTarget").textContent = `目标 L${snap.targetLevel}`;
  if (!points.length) {
    line.setAttribute("d", "");
    area.setAttribute("d", "");
    dot.setAttribute("cx", "0");
    dot.setAttribute("cy", "0");
    caption.textContent = "等待本地 mock 采样。";
    return;
  }

  const left = 10;
  const right = 630;
  const top = 18;
  const bottom = 132;
  const mapY = (value) => bottom - (clamp(Number(value) || 0, 0, 100) / 100) * (bottom - top);
  const coords = points.map((point, index) => {
    const x = points.length === 1 ? right : left + (right - left) * (index / (points.length - 1));
    return [x, mapY(point.healthScore)];
  });
  const path = coords.map(([x, y], index) => `${index === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`).join(" ");
  line.setAttribute("d", path);
  const last = coords[coords.length - 1];
  area.setAttribute("d", `${path} L${last[0].toFixed(1)},150 L${coords[0][0].toFixed(1)},150 Z`);
  dot.setAttribute("cx", last[0].toFixed(1));
  dot.setAttribute("cy", last[1].toFixed(1));

  const latest = points[points.length - 1];
  caption.textContent = `最近 ${points.length} 个本地采样 · 健康分 ${number(snap.healthScore)} · mock 严重度 ${number(latest.severity)} / 5`;
}

const actionMessages = {
  drill: "自动演练已启动：逐级降级至只读，停留后自动逆序恢复。",
  degrade: "故障注入开始：mock 指标将按阶梯逐级抬升。",
  recover: "恢复曲线开始：系统仅在健康窗口满足后逆序逐级放量。",
  pause: "mock 采样已暂停，当前降级状态保持不变。",
  reset: "演练已重置，服务回到正常状态。",
};

async function runAction(action) {
  const buttons = [...document.querySelectorAll("[data-action]")];
  buttons.forEach((button) => { button.disabled = true; });
  $("#actionNote").textContent = "正在向本地 mock 发送控制指令…";
  try {
    const response = await fetch(`/api/mock/${action}`, { method: "POST" });
    if (!response.ok) {
      const body = await response.text();
      throw new Error(body || `HTTP ${response.status}`);
    }
    await response.json();
    $("#actionNote").textContent = actionMessages[action] || "操作已生效。";
    showToast(actionMessages[action] || "操作已生效。");
    await fetchStatus();
  } catch (error) {
    $("#actionNote").textContent = "操作失败，请检查本地后端。";
    showToast(`操作失败：${error.message}`, true);
  } finally {
    buttons.forEach((button) => { button.disabled = false; });
  }
}

updateClock();
setInterval(updateClock, 1000);

document.querySelectorAll("[data-action]").forEach((button) => {
  button.addEventListener("click", () => runAction(button.dataset.action));
});

fetchStatus();
setInterval(fetchStatus, 2000);
