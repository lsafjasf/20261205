const runButton = document.querySelector("#run-button");
const errorBox = document.querySelector("#error");

async function request(path, options = {}) {
  const response = await fetch(path, options);
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload.error || `请求失败（HTTP ${response.status}）`);
  }
  return payload;
}

function showError(message) {
  errorBox.textContent = message;
  errorBox.hidden = false;
}

function clearError() {
  errorBox.hidden = true;
}

function escapeHTML(value) {
  return String(value).replace(/[&<>"']/g, (character) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  })[character]);
}

function formatTime(value) {
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

function statusLabel(status) {
  return {
    awaiting_review: "待复核",
    ready: "可发布",
    released: "已发布",
  }[status] || status;
}

async function loadPolicies() {
  const data = await request("/api/policies");
  document.querySelector("#old-version").textContent = data.old.version;
  document.querySelector("#old-description").textContent = data.old.description;
  document.querySelector("#new-version").textContent = data.new.version;
  document.querySelector("#new-description").textContent = data.new.description;
}

async function loadSamples() {
  const data = await request("/api/samples");
  document.querySelector("#sample-count").textContent = `${data.samples.length} 条`;
  document.querySelector("#sample-list").innerHTML = data.samples
    .map((sample) => `
      <li>
        <code>${escapeHTML(sample.id)}</code>
        <span>${escapeHTML(sample.text)}</span>
      </li>`)
    .join("");
}

async function loadRuns() {
  const data = await request("/api/simulations");
  const target = document.querySelector("#run-list");
  if (!data.runs.length) {
    target.innerHTML = '<p class="empty">还没有模拟运行，点击右上角开始。</p>';
    return;
  }
  target.innerHTML = data.runs.map((run) => `
    <article class="run-row">
      <div>
        <a href="/simulations/${encodeURIComponent(run.id)}">${escapeHTML(run.id)}</a>
        <div class="run-meta">
          <span>${escapeHTML(formatTime(run.createdAt))}</span>
          <span>新增阻断 ${run.summary.newlyBlocked}</span>
          <span>解除阻断 ${run.summary.unblocked}</span>
          <span>分类变化 ${run.summary.classificationChanged}</span>
          <span>高风险 ${run.summary.highRiskReviewed}/${run.summary.highRisk}</span>
        </div>
      </div>
      <span class="status ${escapeHTML(run.release.status)}">${escapeHTML(statusLabel(run.release.status))}</span>
    </article>`).join("");
}

runButton.addEventListener("click", async () => {
  clearError();
  runButton.disabled = true;
  runButton.textContent = "正在模拟…";
  try {
    const run = await request("/api/simulations", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });
    window.location.assign(`/simulations/${encodeURIComponent(run.id)}`);
  } catch (error) {
    showError(error.message);
    runButton.disabled = false;
    runButton.textContent = "运行新模拟";
  }
});

Promise.all([loadPolicies(), loadSamples(), loadRuns()]).catch((error) => showError(error.message));
