"use strict";

function renderEditor() {
  const r = state.current;
  $("editorTitle").textContent = r
    ? `分级评分规则 v${r.version}（${r.status === "published" ? "已发布，只读" : "草稿可编辑"}）`
    : "分级评分规则";
  $("goalInput").value = r ? r.goal : (state.task ? state.task.goal : "");
  $("goalInput").disabled = isPublished();

  const published = isPublished();
  ["candidateBtn", "saveBtn", "publishBtn", "validateBtn"].forEach((id) => {
    $(id).disabled = published;
  });
  renderIssues(r ? r.issues || [] : []);

  const list = $("dimensionList");
  if (!r || r.dimensions.length === 0) {
    list.innerHTML = '<p class="muted">暂无维度，点击“生成分级候选”或“基于当前版本新建”开始。</p>';
    return;
  }
  list.innerHTML = r.dimensions.map((dim, di) => renderDimension(dim, di, published)).join("");
  bindEditorEvents(published);
}

function renderDimension(dim, di, published) {
  const levels = [...dim.levels]
    .sort((a, b) => a.score - b.score)
    .map((lvl) => renderLevel(di, lvl, published))
    .join("");
  return `
  <div class="dimension" data-dim="${di}">
    <div class="dim-head">
      <input class="dim-name" value="${esc(dim.name)}" placeholder="维度名称" ${published ? "disabled" : ""}>
      <input class="weight" type="number" step="0.1" min="0" max="1"
        value="${dim.weight}" title="权重" ${published ? "disabled" : ""}>
      ${published ? "" : '<button type="button" class="btn danger del-dim">删除维度</button>'}
    </div>
    <div class="level-grid">${levels}</div>
  </div>`;
}

function renderLevel(di, lvl, published) {
  const chips = lvl.evidence.map((sid) => `
    <span class="chip" data-sample="${esc(sid)}">
      ${esc(sampleTitle(sid))}
      ${published ? "" : '<button type="button" class="unbind" title="解除绑定">×</button>'}
    </span>`).join("");
  const options = state.samples
    .filter((sm) => !lvl.evidence.includes(sm.id))
    .map((sm) => `<option value="${esc(sm.id)}">${esc(sm.title)}（${sm.kind === "positive" ? "正" : "反"}）</option>`)
    .join("");
  const picker = published ? "" : `
    <select class="bind-picker">
      <option value="">绑定样例…</option>${options}
    </select>`;
  return `
  <div class="level-row" data-score="${lvl.score}">
    <div class="level-top">
      <input class="level-score" type="number" min="1" max="10" value="${lvl.score}" ${published ? "disabled" : ""}>
      <input class="level-name" value="${esc(lvl.name)}" ${published ? "disabled" : ""}>
    </div>
    <textarea class="level-desc" rows="2" ${published ? "disabled" : ""}>${esc(lvl.description)}</textarea>
    <div class="evidence-line">
      <span class="muted">证据：</span>${chips}${picker}
    </div>
  </div>`;
}

function bindEditorEvents(published) {
  if (published) return;
  const list = $("dimensionList");

  list.querySelectorAll(".del-dim").forEach((btn) => {
    btn.addEventListener("click", () => {
      const di = Number(btn.closest(".dimension").dataset.dim);
      state.current.dimensions.splice(di, 1);
      renderEditor();
    });
  });

  list.querySelectorAll(".dim-name").forEach((input) => {
    input.addEventListener("change", () => {
      const di = Number(input.closest(".dimension").dataset.dim);
      state.current.dimensions[di].name = input.value;
    });
  });

  list.querySelectorAll(".weight").forEach((input) => {
    input.addEventListener("change", () => {
      const di = Number(input.closest(".dimension").dataset.dim);
      state.current.dimensions[di].weight = Number(input.value) || 0;
    });
  });

  list.querySelectorAll(".level-row").forEach((row) => {
    const di = Number(row.closest(".dimension").dataset.dim);
    const findLevel = () => state.current.dimensions[di].levels
      .find((l) => l.score === Number(row.dataset.score));

    row.querySelector(".level-score").addEventListener("change", (e) => {
      const lvl = findLevel();
      lvl.score = Number(e.target.value) || 0;
      row.dataset.score = String(lvl.score);
    });
    row.querySelector(".level-name").addEventListener("change", (e) => {
      findLevel().name = e.target.value;
    });
    row.querySelector(".level-desc").addEventListener("change", (e) => {
      findLevel().description = e.target.value;
    });
    row.querySelectorAll(".unbind").forEach((btn) => {
      btn.addEventListener("click", () => {
        const sid = btn.closest(".chip").dataset.sample;
        const lvl = findLevel();
        lvl.evidence = lvl.evidence.filter((x) => x !== sid);
        renderEditor();
      });
    });
    row.querySelector(".bind-picker").addEventListener("change", (e) => {
      if (!e.target.value) return;
      const lvl = findLevel();
      if (!lvl.evidence.includes(e.target.value)) {
        lvl.evidence.push(e.target.value);
      }
      renderEditor();
    });
  });
}

function renderIssues(issues) {
  const box = $("issueBox");
  if (!issues || issues.length === 0) {
    box.className = "issue-box has-ok";
    box.innerHTML = '<div class="issue-item">✓ 当前规则未发现等级重叠、证据不足或不可观察描述问题。</div>';
    return;
  }
  const hasError = issues.some((i) => i.severity === "error");
  box.className = "issue-box " + (hasError ? "has-error" : "has-warning");
  box.innerHTML = issues.map((i) =>
    `<div class="issue-item ${i.severity}">${i.severity === "error" ? "【阻断】" : "【提示】"}${esc(i.message)}</div>`
  ).join("");
}

function renderHistory() {
  const box = $("historyBox");
  if (state.judgments.length === 0) {
    box.innerHTML = '<p class="muted">该版本暂无判定记录。</p>';
    return;
  }
  box.innerHTML = state.judgments.map((j) => `
    <div class="judgment-card ${j.reused ? "reused" : ""}">
      <div class="jhead">
        <span>${esc(sampleTitle(j.sampleId))}</span>
        <span>${j.totalScore} 分 ${j.reused ? '<span class="tag draft">沿用 v' + j.sourceVersion + "</span>" : ""}</span>
      </div>
      <div class="jrow">判定 ${esc(j.id)} · 记录于 ${esc(j.createdAt)}</div>
      ${j.results.map((res) => {
        const dim = state.current && state.current.dimensions.find((d) => d.id === res.dimensionId);
        return `<div class="jrow">· ${esc(dim ? dim.name : res.dimensionId)}：${res.score} 分</div>`;
      }).join("")}
    </div>`).join("");
}
