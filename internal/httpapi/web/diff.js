const errorBox = document.querySelector("#error");
const releaseButton = document.querySelector("#release-button");
const runID = decodeURIComponent(window.location.pathname.split("/").filter(Boolean).pop());
let currentData = null;

function showError(message) {
  errorBox.textContent = message;
  errorBox.hidden = false;
}

function clearError() {
  errorBox.hidden = true;
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (character) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  })[character]);
}

function formatTime(value) {
  if (!value) return "—";
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

function actionBadge(blocked) {
  return blocked
    ? '<span class="action blocked">阻断</span>'
    : '<span class="action allowed">放行</span>';
}

function changeTags(change) {
  const tags = [];
  if (change.newlyBlocked) tags.push('<span class="change-tag added">新增阻断</span>');
  if (change.unblocked) tags.push('<span class="change-tag removed">解除阻断</span>');
  if (change.classificationChanged) tags.push('<span class="change-tag moved">分类变化</span>');
  if (change.highRisk) tags.push('<span class="change-tag risk">高风险</span>');
  return tags.join("");
}

async function request(path, options = {}) {
  const response = await fetch(path, options);
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    const unreviewed = payload.details?.unreviewedSampleIds;
    const detailText = unreviewed?.length ? `：${unreviewed.join(", ")}` : "";
    throw new Error((payload.error || `请求失败（HTTP ${response.status}）`) + detailText);
  }
  return payload;
}

function itemCard(change, withReview = false) {
  const review = change.review;
  const reviewBlock = withReview ? `
    <div class="review-row">
      <div>
        ${review
          ? `<strong class="reviewed">已查看</strong>
             <span class="muted">由 ${escapeHTML(review.reviewer)} 于 ${escapeHTML(formatTime(review.reviewedAt))}</span>
             ${review.note ? `<span class="review-note">${escapeHTML(review.note)}</span>` : ""}`
          : '<strong class="unreviewed">尚未查看</strong><span class="muted">请确认此差异后再发布。</span>'}
      </div>
      ${review ? "" : `<button class="secondary review-button" type="button" data-sample-id="${escapeHTML(change.sampleId)}">确认已查看</button>`}
    </div>` : "";
  return `
    <article class="change-card${change.highRisk ? " risk" : ""}">
      <div class="change-heading">
        <code>${escapeHTML(change.sampleId)}</code>
        <div class="change-tags">${changeTags(change)}</div>
      </div>
      <p class="sample-text">${escapeHTML(change.text)}</p>
      <div class="eval-grid">
        <div class="eval old">
          <span class="eval-label">旧版 ${escapeHTML(change.old.policyVersion)}</span>
          <div>${actionBadge(change.old.blocked)}</div>
          <span class="classification">${escapeHTML(change.old.classification)}</span>
          <span class="confidence">置信度 ${(change.old.confidence * 100).toFixed(0)}%</span>
        </div>
        <div class="eval-arrow">→</div>
        <div class="eval new">
          <span class="eval-label">新版 ${escapeHTML(change.new.policyVersion)}</span>
          <div>${actionBadge(change.new.blocked)}</div>
          <span class="classification">${escapeHTML(change.new.classification)}</span>
          <span class="confidence">置信度 ${(change.new.confidence * 100).toFixed(0)}%</span>
        </div>
      </div>
      ${change.highRiskReasons?.length ? `
        <div class="risk-reasons">
          ${change.highRiskReasons.map((reason) => `<span>${escapeHTML(reason)}</span>`).join("")}
        </div>` : ""}
      ${reviewBlock}
    </article>`;
}

function fillList(selector, items, withReview = false) {
  const target = document.querySelector(selector);
  target.innerHTML = items.length
    ? items.map((item) => itemCard(item, withReview)).join("")
    : '<p class="empty">没有此类差异。</p>';
}

function renderSummary(data) {
  const cards = [
    ["固定样本", data.summary.sampleCount, "全部样本均参与比较"],
    ["新增阻断", data.summary.newlyBlocked, "新版风险收紧"],
    ["解除阻断", data.summary.unblocked, "新版风险放宽"],
    ["分类变化", data.summary.classificationChanged, "分类归一化变化"],
    ["高风险复核", `${data.summary.highRiskReviewed}/${data.summary.highRisk}`, "发布门禁"],
  ];
  document.querySelector("#summary").innerHTML = cards.map(([label, value, help]) => `
    <div class="summary-card">
      <span>${escapeHTML(label)}</span>
      <strong>${escapeHTML(value)}</strong>
      <small>${escapeHTML(help)}</small>
    </div>`).join("");
}

function renderRelease(data) {
  const total = data.summary.highRisk;
  const reviewed = data.summary.highRiskReviewed;
  const isReleased = data.release.status === "released";
  const ready = total === 0 || reviewed === total;
  document.querySelector("#release-state").innerHTML = isReleased
    ? `<span class="status released">已发布</span><small>${escapeHTML(data.release.releasedBy)} · ${escapeHTML(formatTime(data.release.releasedAt))}</small>`
    : `<span class="status ${escapeHTML(data.release.status)}">${ready ? "门禁已通过" : "待复核"}</span>`;
  document.querySelector("#review-progress").textContent = `${reviewed}/${total}`;
  document.querySelector("#release-hint").textContent = isReleased
    ? `新版策略已发布；快照不可再修改。`
    : ready
      ? "高风险差异已全部确认，可以发布。"
      : `还有 ${total - reviewed} 项高风险差异未确认。`;
  releaseButton.disabled = isReleased || !ready;
  releaseButton.textContent = isReleased ? "已发布" : "发布新版策略";
}

function bindReviewButtons(data) {
  document.querySelectorAll(".review-button").forEach((button) => {
    button.addEventListener("click", async () => {
      clearError();
      button.disabled = true;
      button.textContent = "确认中…";
      try {
        const updated = await request(`/api/simulations/${encodeURIComponent(runID)}/reviews`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            sampleId: button.dataset.sampleId,
            reviewer: "release-reviewer",
            note: "已在差异页查看高风险差异",
          }),
        });
        render(updated);
      } catch (error) {
        showError(error.message);
        button.disabled = false;
        button.textContent = "确认已查看";
      }
    });
  });
}

function render(data) {
  currentData = data;
  document.querySelector("#run-meta").textContent =
    `${data.runId} · ${formatTime(data.createdAt)} · 旧版 ${data.oldPolicy.version} → 新版 ${data.newPolicy.version}`;
  renderSummary(data);
  renderRelease(data);
  document.querySelector("#newly-blocked-count").textContent = data.newlyBlocked.length;
  document.querySelector("#unblocked-count").textContent = data.unblocked.length;
  document.querySelector("#classification-count").textContent = data.classificationChanges.length;
  fillList("#high-risk-list", data.highRisk, true);
  fillList("#newly-blocked-list", data.newlyBlocked, false);
  fillList("#unblocked-list", data.unblocked, false);
  fillList("#classification-list", data.classificationChanges, false);
  document.querySelector("#snapshot-footer").textContent = `JSON 快照：${data.snapshotFile}`;
  bindReviewButtons(data);
}

releaseButton.addEventListener("click", async () => {
  clearError();
  releaseButton.disabled = true;
  releaseButton.textContent = "发布中…";
  try {
    await request(`/api/simulations/${encodeURIComponent(runID)}/release`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ releasedBy: "release-manager" }),
    });
    const refreshed = await request(`/api/simulations/${encodeURIComponent(runID)}/diff`);
    render(refreshed);
  } catch (error) {
    showError(error.message);
    renderRelease(currentData);
  }
});

async function start() {
  if (!runID) {
    showError("URL 中缺少模拟运行 ID。");
    return;
  }
  try {
    const data = await request(`/api/simulations/${encodeURIComponent(runID)}/diff`);
    render(data);
  } catch (error) {
    showError(error.message);
    document.querySelector("#run-meta").textContent = "差异加载失败。";
  }
}

start();
