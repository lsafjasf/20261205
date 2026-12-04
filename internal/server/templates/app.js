const esc = (s) => String(s ?? "").replace(/[&<>"']/g,
  (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

const badge = (status) => `<span class="badge ${esc(status)}">${esc(status)}</span>`;

function partHTML(part) {
  if (part.kind === "text") {
    return `<div class="part"><b>文字</b><div>${esc(part.text)}</div>
      <div class="meta">到达 ${esc(new Date(part.arrivedAt).toLocaleTimeString())}</div></div>`;
  }
  if (part.kind === "tool-result") {
    return `<div class="part"><b>工具结果</b> <code>${esc(part.toolCall)}</code>
      <div>${esc(part.toolOutput)}</div>
      <div class="meta">到达 ${esc(new Date(part.arrivedAt).toLocaleTimeString())}</div></div>`;
  }
  const a = part.attachment;
  const parse = a.parse ? `<div class="meta">mock 解析：${esc(a.parse.summary)}</div>` : "";
  const err = a.error ? `<div class="meta" style="color:#b42318">${esc(a.error)}</div>` : "";
  return `<div class="part"><b>附件</b> ${esc(a.name)} ${badge(a.status)}
    <div class="meta">类型 ${esc(a.kind)} · 尝试 ${a.attempts} 次 · 指纹 <code>${esc(a.hash.slice(0, 16))}…</code></div>
    ${parse}${err}</div>`;
}

async function loadMessages() {
  const res = await fetch("/api/messages");
  const msgs = await res.json();
  document.getElementById("messages").innerHTML = msgs.map((m) => `
    <article class="msg">
      <h3><span>${esc(m.id)} · ${esc(m.role)}</span>
        <span class="${esc(m.status)}">${esc(m.status)}</span></h3>
      ${m.parts.map(partHTML).join("")}
      ${m.failedCount > 0
        ? `<button onclick="retry('${esc(m.id)}', this)">仅重试失败片段（${m.failedCount}）</button>`
        : ""}
    </article>`).join("");
}

async function retry(id, btn) {
  btn.disabled = true; btn.textContent = "重试中…";
  const res = await fetch(`/api/messages/${encodeURIComponent(id)}/retry`, { method: "POST" });
  const report = await res.json();
  console.log("retry report", report);
  await loadMessages();
}

function connectStream() {
  const es = new EventSource("/api/stream");
  es.onopen = () => { document.getElementById("conn").textContent = "SSE 已连接"; };
  es.onerror = () => { document.getElementById("conn").textContent = "SSE 重连中…"; };
  es.addEventListener("text", refreshSoon);
  es.addEventListener("attachment", refreshSoon);
  es.addEventListener("tool", refreshSoon);
  es.onmessage = (ev) => {
    const data = JSON.parse(ev.data);
    const row = document.createElement("div");
    row.className = "ev";
    row.innerHTML = `<b>#${data.seq}</b> ${esc(data.kind)} — ${esc(data.message)}`;
    const box = document.getElementById("stream");
    box.prepend(row);
  };
}

let timer = null;
function refreshSoon() {
  clearTimeout(timer);
  timer = setTimeout(loadMessages, 120);
}

loadMessages();
connectStream();
