const $ = (id) => document.getElementById(id);
const ctx = () => ({
  tenant: $("tenant").value,
  role: $("role").value,
  dataLevel: $("dataLevel").value,
});

let catalog = [];
let applying = null;

async function api(path, opts) {
  const res = await fetch(path, opts && {
    method: opts.method || "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(opts.body || {}),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function toast(msg) {
  const t = $("toast");
  t.textContent = msg;
  t.style.opacity = 1;
  setTimeout(() => (t.style.opacity = 0), 2200);
}

const esc = (s) => String(s).replace(/[&<>"]/g, (c) =>
  ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));

async function loadCapabilities() {
  const { tenant, role, dataLevel } = ctx();
  const list = await api(`/api/capabilities?tenant=${tenant}&role=${role}&dataLevel=${dataLevel}`);
  $("capTable").querySelector("tbody").innerHTML = list.map((c) => `
    <tr>
      <td><b>${esc(c.name)}</b><br><span class="muted">${esc(c.id)} · 需 ${esc(c.minDataLevel)}</span></td>
      <td><span class="tag">${esc(c.source)}</span></td>
      <td>${esc(c.grantedDataLevel)}</td>
      <td>${c.available ? '<span class="tag on">可用</span>' : '<span class="tag off">数据等级不符</span>'}</td>
    </tr>`).join("") || '<tr><td colspan="4" class="muted">当前身份暂无可用能力</td></tr>';
}

async function loadCatalog() {
  catalog = await api("/api/catalog");
  $("catalogTable").querySelector("tbody").innerHTML = catalog.map((c) => `
    <tr>
      <td><b>${esc(c.name)}</b><br><span class="muted">${esc(c.id)} · 最低 ${esc(c.minDataLevel)}</span></td>
      <td>
        <ul class="impact">${c.impactScope.map((i) => `<li>${esc(i)}</li>`).join("")}</ul>
        <span class="muted">到期策略：${esc(c.expiryPolicy)}</span>
      </td>
      <td><button class="ghost" onclick="startApply('${esc(c.id)}')">申请</button></td>
    </tr>`).join("");
}

function startApply(capId) {
  applying = catalog.find((c) => c.id === capId);
  const { tenant, role, dataLevel } = ctx();
  $("applyCard").hidden = false;
  $("applyDetail").innerHTML = `
    <p>将以 <b>${esc(tenant)} / ${esc(role)}</b> 身份申请
    <b>${esc(applying.name)}</b>（数据等级 ${esc(dataLevel)}）。</p>
    <p class="muted">影响范围：</p>
    <ul class="impact">${applying.impactScope.map((i) => `<li>${esc(i)}</li>`).join("")}</ul>
    <p class="muted">到期策略：${esc(applying.expiryPolicy)}</p>`;
}

async function submitRequest() {
  const { tenant, role, dataLevel } = ctx();
  const req = await api("/api/requests", { body: {
    tenant, role, dataLevel,
    capabilityId: applying.id,
    reason: $("reason").value,
  }});
  toast(`已提交申请 ${req.id}，等待评审`);
  $("applyCard").hidden = true;
  $("reason").value = "";
  refresh();
}

const fmtTime = (t) => t && !t.startsWith("0001") ? new Date(t).toLocaleString() : "—";

async function loadRequests() {
  const { tenant, role } = ctx();
  const data = await api(`/api/permissions?tenant=${tenant}&role=${role}`);
  $("reqTable").querySelector("tbody").innerHTML = data.requests.map((r) => {
    const status = r.revoked ? '<span class="tag off">已撤销</span>'
      : r.status === "pending" ? '<span class="tag pend">待评审</span>'
      : r.status === "approved" ? '<span class="tag on">已批准</span>'
      : '<span class="tag off">已拒绝</span>';
    const ops = r.status === "pending"
      ? `<button class="ok" onclick="decide('${r.id}','approve')">通过</button>
         <button class="danger" onclick="decide('${r.id}','reject')">拒绝</button>`
      : r.status === "approved" && !r.revoked
        ? `<button class="danger" onclick="revoke('${r.id}')">撤销</button>` : "";
    return `<tr>
      <td>${esc(r.id)}<br><span class="muted">${fmtTime(r.requestedAt)}</span></td>
      <td>${esc(r.capabilityId)} @ ${esc(r.dataLevel)}<br><span class="muted">${esc(r.reason || "")}</span></td>
      <td><ul class="impact">${r.impactScope.map((i) => `<li>${esc(i)}</li>`).join("")}</ul></td>
      <td>${esc(r.expiryPolicy)}<br><span class="muted">到期：${fmtTime(r.expiresAt)}</span></td>
      <td>${status}</td><td>${ops}</td>
    </tr>`;
  }).join("") || '<tr><td colspan="6" class="muted">暂无审批记录</td></tr>';
}

async function decide(id, action) {
  await api(`/api/requests/${id}/${action}`, { body: { decidedBy: "reviewer" } });
  toast(action === "approve" ? "已通过（仅对新会话生效）" : "已拒绝");
  refresh();
}

async function revoke(id) {
  await api(`/api/requests/${id}/revoke`, { body: { actor: "reviewer" } });
  toast("已撤销，立即生效");
  refresh();
}

async function newSession() {
  const { tenant, role } = ctx();
  const s = await api("/api/sessions", { body: { tenant, role } });
  toast(`新会话 ${s.id} 已授权 ${s.grants.length} 项能力`);
  refresh();
}

async function loadSessions() {
  const list = await api("/api/sessions");
  $("sessTable").querySelector("tbody").innerHTML = list.map((s) => `
    <tr>
      <td>${esc(s.id)}<br><span class="muted">${fmtTime(s.createdAt)}</span></td>
      <td>${esc(s.tenant)} / ${esc(s.role)}</td>
      <td>${s.effective.map((g) =>
        `<span class="tag ${g.revoked ? "off" : "on"}">${esc(g.capabilityId)}${g.revoked ? "（已撤销）" : ""}</span>`
      ).join(" ") || '<span class="muted">无</span>'}</td>
    </tr>`).join("") || '<tr><td colspan="3" class="muted">暂无会话</td></tr>';
}

async function loadAudit() {
  const list = await api("/api/audit");
  $("auditTable").querySelector("tbody").innerHTML = list.slice().reverse().map((a) => `
    <tr>
      <td class="muted">${fmtTime(a.at)}</td>
      <td><span class="tag">${esc(a.action)}</span></td>
      <td>${esc(a.actor)}<br><span class="muted">${esc(a.subject)}</span></td>
      <td>${esc(a.detail)}</td>
    </tr>`).join("") || '<tr><td colspan="4" class="muted">暂无审计记录</td></tr>';
}

async function refresh() {
  try {
    await Promise.all([loadCapabilities(), loadRequests(), loadSessions(), loadAudit()]);
  } catch (e) { toast("加载失败：" + e.message); }
}

$("reload").onclick = refresh;
$("newSession").onclick = () => newSession().catch((e) => toast(e.message));
$("submitReq").onclick = () => submitRequest().catch((e) => toast(e.message));
$("cancelReq").onclick = () => { $("applyCard").hidden = true; };

loadCatalog().then(refresh).catch((e) => toast(e.message));
