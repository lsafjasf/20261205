// 共享工具
async function api(path, opts) {
  const res = await fetch(path, opts);
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || res.statusText);
  }
  return res.json();
}
const post = (path, body) => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });
const put = (path, body) => api(path, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
const pageId = () => new URLSearchParams(location.search).get("id");

// ---------- 首页 ----------
async function runTool(type) {
  const res = await post("/api/tool/run", { type });
  location.href = "/result.html?id=" + res.id;
}

async function initIndex() {
  const results = await api("/api/results");
  document.getElementById("results").innerHTML = (results || [])
    .map((r) => `<li><a href="/result.html?id=${r.id}">${esc(r.title)}</a>
      <span class="badge">${r.type}</span>
      <span class="hint">${esc(r.createdAt)} 合并 ${r.mergeCount} 次</span></li>`)
    .join("") || "<li class='hint'>暂无结果</li>";
  const views = await api("/api/views");
  document.getElementById("views").innerHTML = (views || [])
    .map((v) => `<li><a href="/view.html?id=${v.id}">${esc(v.name)}</a>
      <span class="hint">结果 ${esc(v.resultId)} · 标记 ${Object.keys(v.marks || {}).length} 条</span></li>`)
    .join("") || "<li class='hint'>暂无派生视图</li>";
}

// ---------- 结果详情页：按类型渲染可展开视图 ----------
function renderTable(payload) {
  const head = payload.columns.map((c) => `<th>${esc(c)}</th>`).join("");
  const rows = payload.rows.map((row) => {
    const cells = payload.columns.map((c) => `<td>${esc(JSON.stringify(row[c]) ?? "")}</td>`).join("");
    const detail = `<tr><td colspan="${payload.columns.length}"><pre>${esc(JSON.stringify(row, null, 2))}</pre></td></tr>`;
    return `<tbody class="expandable"><tr class="row-head">${cells}</tr>${detail}</tbody>`;
  }).join("");
  return `<table class="tbl"><thead><tr>${head}</tr></thead>${rows}</table>
    <p class="hint">点击行展开原始 JSON</p>`;
}

function renderTreeNode(node) {
  const kids = (node.children || []).map(renderTreeNode).join("");
  const label = `${esc(node.name)}${node.size ? ` <span class="hint">(${node.size} B)</span>` : ""}`;
  if (!kids) return `<div class="leaf">📄 ${label}</div>`;
  return `<details open><summary>📁 ${label}</summary>${kids}</details>`;
}

function renderTree(payload) {
  return renderTreeNode(payload.root);
}

function renderLog(payload) {
  return payload.lines.map((l) => `
    <details>
      <summary><span class="level-${esc(l.level)}">[${esc(l.level)}]</span>
        ${esc(l.ts)} ${esc(l.source)} — ${esc(l.msg)}</summary>
      <pre>${esc(JSON.stringify(l, null, 2))}</pre>
    </details>`).join("");
}

function renderPayload(type, payload) {
  if (type === "table") return renderTable(payload);
  if (type === "tree") return renderTree(payload);
  if (type === "log") return renderLog(payload);
  return `<pre>${esc(JSON.stringify(payload, null, 2))}</pre>`;
}

// 表格行点击展开/收起
document.addEventListener("click", (e) => {
  const head = e.target.closest("tr.row-head");
  if (head) {
    const detail = head.nextElementSibling;
    if (detail) detail.style.display = detail.style.display === "none" ? "" : "none";
  }
});

async function initResult() {
  const id = pageId();
  const res = await api("/api/results/" + id);
  document.getElementById("title").textContent = `${res.title}（${res.type}）`;
  document.getElementById("download").href = `/api/results/${id}/raw`;
  document.getElementById("content").innerHTML = renderPayload(res.type, res.payload);
  if (res.interpretation) {
    document.getElementById("interp-card").hidden = false;
    document.getElementById("interpretation").textContent = res.interpretation;
  }
  document.getElementById("btn-interpret").onclick = async () => {
    const r = await post(`/api/results/${id}/interpret`);
    document.getElementById("interp-card").hidden = false;
    document.getElementById("interpretation").textContent = r.interpretation;
  };
  document.getElementById("btn-extend").onclick = async () => {
    const r = await post(`/api/results/${id}/extend`);
    document.getElementById("content").innerHTML = renderPayload(r.type, r.payload);
    alert(`新增回包已合并（第 ${r.mergeCount} 次），派生视图中的人工注释保持不变`);
  };
  document.getElementById("btn-new-view").onclick = async () => {
    const name = prompt("派生视图名称：", "我的视图");
    if (name === null) return;
    const v = await post(`/api/results/${id}/views`, { name });
    location.href = "/view.html?id=" + v.id;
  };
  const views = await api("/api/views");
  document.getElementById("views").innerHTML = (views || [])
    .filter((v) => v.resultId === id)
    .map((v) => `<li><a href="/view.html?id=${v.id}">${esc(v.name)}</a></li>`)
    .join("") || "<li class='hint'>暂无</li>";
}

// ---------- 派生视图页 ----------
async function initView() {
  const id = pageId();
  const data = await api("/api/views/" + id);
  const { view, result, items } = data;
  document.getElementById("title").textContent = `派生视图：${view.name}`;
  document.getElementById("back").href = "/result.html?id=" + result.id;
  document.getElementById("download").href = `/api/results/${result.id}/raw`;
  if (result.type === "log") document.getElementById("filter-level").hidden = false;

  document.getElementById("filter-query").value = view.filter.query || "";
  document.getElementById("filter-level").value = view.filter.level || "";
  document.getElementById("filter-flagged").checked = !!view.filter.flaggedOnly;
  document.getElementById("btn-apply-filter").onclick = async () => {
    await put(`/api/views/${id}/filter`, {
      query: document.getElementById("filter-query").value,
      level: document.getElementById("filter-level").value,
      flaggedOnly: document.getElementById("filter-flagged").checked,
    });
    location.reload();
  };

  const box = document.getElementById("items");
  box.innerHTML = items.map((it) => {
    const m = it.mark || {};
    return `<div class="item ${it.hidden ? "hidden-by-filter" : ""}" data-key="${esc(it.key)}">
      <button class="flag ${m.flagged ? "on" : ""}" title="标记">${m.flagged ? "★" : "☆"}</button>
      <span class="${it.level ? "level-" + esc(it.level) : ""}">${esc(it.label)}</span>
      ${m.note ? `<span class="note">📝 ${esc(m.note)}</span>` : ""}
      <button class="note-btn">注释</button>
      <details><summary>原始条目</summary><pre>${esc(JSON.stringify(it.data, null, 2))}</pre></details>
    </div>`;
  }).join("");

  box.addEventListener("click", async (e) => {
    const row = e.target.closest(".item");
    if (!row) return;
    const key = row.dataset.key;
    const cur = items.find((i) => i.key === key);
    const mark = (cur && cur.mark) || {};
    if (e.target.classList.contains("flag")) {
      await put(`/api/views/${id}/marks/${encodeURIComponent(key)}`,
        { flagged: !mark.flagged, note: mark.note || "" });
      location.reload();
    } else if (e.target.classList.contains("note-btn")) {
      const note = prompt("注释内容：", mark.note || "");
      if (note === null) return;
      await put(`/api/views/${id}/marks/${encodeURIComponent(key)}`,
        { flagged: !!mark.flagged, note });
      location.reload();
    }
  });
}
