// Shared helpers for the error-budget dashboards. Zero external dependencies.
(function () {
  const CATEGORY_META = {
    retry: { label: "重试", color: "#8b5cf6", tag: "retry" },
    timeout: { label: "超时", color: "#f59e0b", tag: "timeout" },
    schema: { label: "Schema 错误", color: "#ef4444", tag: "schema" },
    cancel: { label: "用户取消", color: "#94a3b8", tag: "cancel" }
  };

  async function api(path, options) {
    const opts = Object.assign({ headers: { "Content-Type": "application/json" } }, options);
    if (opts.body && typeof opts.body !== "string") opts.body = JSON.stringify(opts.body);
    const resp = await fetch(path, opts);
    let data = null;
    try { data = await resp.json(); } catch (e) { data = {}; }
    if (!resp.ok || data.ok === false) {
      throw new Error(data.error || ("HTTP " + resp.status));
    }
    return data;
  }

  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }

  function fmtTime(t) {
    if (!t) return "-";
    const d = new Date(t);
    if (isNaN(d.getTime())) return esc(t);
    const p = (n) => String(n).padStart(2, "0");
    return p(d.getHours()) + ":" + p(d.getMinutes()) + ":" + p(d.getSeconds());
  }

  function fmtDateTime(t) {
    if (!t) return "-";
    const d = new Date(t);
    if (isNaN(d.getTime())) return esc(t);
    const p = (n) => String(n).padStart(2, "0");
    return d.getFullYear() + "-" + p(d.getMonth() + 1) + "-" + p(d.getDate()) +
      " " + p(d.getHours()) + ":" + p(d.getMinutes()) + ":" + p(d.getSeconds());
  }

  function fmtNum(v, digits) {
    if (v == null || isNaN(v)) return "0";
    if (digits != null) return Number(v).toFixed(digits);
    return Math.round(v).toLocaleString("zh-CN");
  }

  function pct(v, digits) {
    if (v == null || isNaN(v)) return "0%";
    return (v * 100).toFixed(digits == null ? 1 : digits) + "%";
  }

  function remainingText(expiresAt) {
    if (!expiresAt) return "-";
    const ms = new Date(expiresAt).getTime() - Date.now();
    if (ms <= 0) return "已到期";
    const s = Math.floor(ms / 1000);
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const sec = s % 60;
    if (h > 0) return h + " 小时 " + m + " 分 " + sec + " 秒";
    if (m > 0) return m + " 分 " + sec + " 秒";
    return sec + " 秒";
  }

  let toastTimer = null;
  function toast(msg, isError) {
    let el = document.getElementById("toast");
    if (!el) {
      el = document.createElement("div");
      el.id = "toast";
      el.className = "toast";
      document.body.appendChild(el);
    }
    el.textContent = msg;
    el.classList.toggle("error", !!isError);
    el.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.remove("show"), 3600);
  }

  function categoryTag(cat) {
    if (!cat) return '<span class="tag ok">成功</span>';
    const meta = CATEGORY_META[cat] || { label: cat, tag: "sys" };
    return '<span class="tag ' + meta.tag + '">' + esc(meta.label) + "</span>";
  }

  function eventTag(ev) {
    if (ev.kind === "terminal") return categoryTag(ev.category);
    if (ev.kind === "retry_attempt") return '<span class="tag retry">重试</span>';
    if (ev.kind === "circuit_reject") return '<span class="tag schema">拦截</span>';
    return '<span class="tag sys">系统</span>';
  }

  function stateLabel(state) {
    const map = {
      closed: "正常 · 闭合",
      degraded: "降级服务",
      open: "暂停新请求 · 开路",
      half_open: "恢复试探 · 稳定窗口",
      override_healthy: "人工覆盖 · 强制正常",
      override_degrade: "人工覆盖 · 强制降级",
      override_pause: "人工覆盖 · 暂停"
    };
    return map[state] || state;
  }

  window.EB = {
    CATEGORY_META, api, esc, fmtTime, fmtDateTime, fmtNum, pct,
    remainingText, toast, categoryTag, eventTag, stateLabel
  };
})();
