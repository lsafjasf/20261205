// Availability page controller: circuit state, stable window, override JSON.
(function () {
  const { api, esc, fmtTime, fmtDateTime, pct, toast, remainingText, stateLabel, eventTag } = window.EB;
  const $ = (id) => document.getElementById(id);
  let latest = null;

  function renderOverride(data) {
    const o = data.override;
    $("ov-file-path").textContent = data.file_path || "override.json";
    $("override-file-label").textContent = data.file_path || "override.json";
    const box = $("override-current");
    if (!o) {
      box.innerHTML = '<div class="suggestion info"><div class="icon">🟢</div><div>' +
        '<h3>无人工覆盖</h3><p>当前由自动熔断策略控制：连续失败触发降级/暂停，稳定窗口后自动恢复。</p></div></div>';
      return;
    }
    const active = new Date(o.expires_at).getTime() > Date.now();
    box.innerHTML =
      '<dl class="kv">' +
      "<dt>覆盖模式</dt><dd><strong>" + esc(stateLabel("override_" + o.mode)) + "</strong></dd>" +
      "<dt>原因</dt><dd>" + esc(o.reason || "（未填写）") + "</dd>" +
      "<dt>创建时间</dt><dd class='mono'>" + esc(fmtDateTime(o.created_at)) + "</dd>" +
      "<dt>到期时间</dt><dd class='mono'><strong>" + esc(fmtDateTime(o.expires_at)) + "</strong> " +
      '<span class="countdown" data-expires="' + esc(o.expires_at) + '">剩余 ' + remainingText(o.expires_at) + "</span></dd>" +
      "<dt>JSON 文件</dt><dd class='mono'>" + esc(data.file_path) +
      (data.file_exists === false ? ' <span style="color:#fca5a5">（文件不存在）</span>' : ' <span style="color:#86efac">（已写入）</span>') +
      "</dd></dl>" +
      (active ? "" : '<p style="color:#fca5a5;font-size:12.5px">覆盖已到期，下一次轮询将自动恢复自动策略。</p>');
  }

  function render(d) {
    latest = d;
    const c = d.availability;
    const b = d.budget;
    const badge = $("state-badge");
    badge.textContent = stateLabel(c.effective_state);
    badge.className = "state-badge state-" + c.effective_state;
    const reasonMap = {
      closed: "断路器闭合：请求正常发往本地 Mock 模型。",
      degraded: "连续失败已触发降级：新请求由本地 Mock 兜底响应。",
      open: "连续失败达到暂停阈值：新请求被快速拒绝（503 语义）。",
      half_open: "冷却结束进入半开：探针成功并满足稳定窗口后闭合恢复。"
    };
    $("state-reason").textContent = c.override_active && c.override
      ? "人工覆盖生效：" + (c.override.reason || c.override.mode) +
        "；到期 " + fmtDateTime(c.override.expires_at) + "。"
      : (reasonMap[c.auto_state] || "状态未知");
    $("avail-value").textContent = b.total ? pct(b.availability_overall, 2) : "–";

    $("fail-streak").textContent = c.consecutive_failures;
    const threshold = c.config.pause_after || 1;
    $("fail-progress").style.width = Math.min(100, (c.consecutive_failures / threshold) * 100) + "%";
    $("fail-threshold").textContent = "降级阈值 " + c.config.degrade_after + " / 暂停阈值 " + c.config.pause_after;

    $("stable-count").textContent = c.stable_successes;
    $("stable-need").textContent = c.config.stable_min_requests;
    const stablePct = Math.min(100, (c.stable_successes / c.config.stable_min_requests) * 100);
    $("stable-progress").style.width = stablePct + "%";
    if (c.stable_remaining_ms > 0) {
      $("stable-time").textContent = "稳定窗口剩余 " + (c.stable_remaining_ms / 1000).toFixed(1) + "s";
    } else if (c.auto_state === "half_open") {
      $("stable-time").textContent = "窗口时长 " + c.config.stable_window_seconds + "s，等待成功计数";
    } else {
      $("stable-time").textContent = "未在稳定观察期（窗口 " + c.config.stable_window_seconds + "s）";
    }

    $("cooldown-left").textContent = c.cooldown_remaining_ms > 0
      ? (c.cooldown_remaining_ms / 1000).toFixed(1) + "s" : "就绪";
    const cdTotal = c.config.cooldown_seconds * 1000;
    const cdElapsed = cdTotal - (c.cooldown_remaining_ms || 0);
    $("cooldown-progress").style.width = cdTotal > 0 ? Math.min(100, (cdElapsed / cdTotal) * 100) + "%" : "100%";
    $("cooldown-label").textContent = "冷却 " + c.config.cooldown_seconds + "s";

    const bsText = { healthy: "健康", warning: "偏快", exhausted: "耗尽" }[b.budget_status] || b.budget_status;
    $("budget-state-text").textContent = bsText;
    $("budget-state-text").style.color = b.budget_status === "exhausted" ? "var(--crit)"
      : b.budget_status === "warning" ? "var(--warn)" : "var(--ok)";
    $("budget-mini").textContent = "已消耗 " + b.budget_consumed + " 单位 · 拦截 " + b.circuit_rejects + " 次";

    $("mock-mode").value = d.mock.mode || "ok";
    $("mock-latency").value = d.mock.latency_ms || 10;
    $("cfg-degrade").value = c.config.degrade_after;
    $("cfg-pause").value = c.config.pause_after;
    $("cfg-cooldown").value = c.config.cooldown_seconds;
    $("cfg-stable-window").value = c.config.stable_window_seconds;
    $("cfg-stable-min").value = c.config.stable_min_requests;

    renderOverride({
      override: c.override || null,
      file_path: d.override_file || "override.json",
      file_exists: d.override_file_exists
    });
    $("availability-suggestions").innerHTML = (d.suggestions || []).map((s) =>
      '<div class="suggestion ' + esc(s.severity) + '"><div class="icon">' +
      ({ critical: "🚨", warning: "⚠️", info: "ℹ️" }[s.severity] || "•") +
      '</div><div><h3>' + esc(s.title) + '</h3><p>' + esc(s.detail) +
      '</p><div class="action">动作：' + esc(s.action) + "</div></div></div>").join("") ||
      '<p class="muted">暂无建议。</p>';

    $("avail-feed").innerHTML = (b.recent || []).slice(0, 12).map((ev) =>
      '<div class="feed-item"><span class="feed-time">' + fmtTime(ev.time) + "</span>" +
      eventTag(ev) + '<span>' + esc(ev.message) + "</span></div>").join("") ||
      '<p class="muted">暂无事件</p>';
  }

  async function load() {
    try { render(await api("/api/availability")); }
    catch (e) { toast("加载可用性状态失败：" + e.message, true); }
  }

  function tickCountdowns() {
    document.querySelectorAll("[data-expires]").forEach((el) => {
      el.textContent = "剩余 " + remainingText(el.dataset.expires);
    });
  }

  $("override-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const body = {
      mode: $("ov-mode").value,
      ttl_seconds: Number($("ov-ttl").value),
      reason: $("ov-reason").value.trim(),
      operator: "ui"
    };
    try {
      const d = await api("/api/override", { method: "POST", body });
      toast("覆盖已保存：到期 " + fmtDateTime(d.override.expires_at));
      await load();
    } catch (err) { toast("设置覆盖失败：" + err.message, true); }
  });

  $("ov-clear").addEventListener("click", async () => {
    try {
      await api("/api/override", { method: "DELETE" });
      toast("人工覆盖已清除，恢复自动策略");
      await load();
    } catch (e) { toast(e.message, true); }
  });

  $("mock-apply").addEventListener("click", async () => {
    try {
      const d = await api("/api/mock/config", {
        method: "POST",
        body: { mode: $("mock-mode").value, latency_ms: Number($("mock-latency").value) }
      });
      toast("Mock 配置已应用：" + d.config.mode);
      load();
    } catch (e) { toast(e.message, true); }
  });

  $("probe-once").addEventListener("click", async () => {
    const btn = $("probe-once"); btn.disabled = true;
    try {
      const d = await api("/api/invoke", { method: "POST", body: { scenario: "probe" } });
      if (d.outcome === "rejected") toast("探针被拦截：" + d.reason, true);
      else if (d.degraded) toast("当前为降级态，探针走本地兜底");
      else if (d.result && d.result.outcome === "success") toast("探针成功 " + d.result.latency_ms + "ms");
      else toast("探针失败并已分类：" + (d.result && d.result.category));
      await load();
    } catch (e) { toast(e.message, true); } finally { btn.disabled = false; }
  });

  function setDrillStatus(msg) { $("drill-status").textContent = msg; }

  $("drill-outage").addEventListener("click", async (e) => {
    const btn = e.currentTarget; btn.disabled = true;
    setDrillStatus("故障演练执行中：连续 6 次探针会真实经过熔断门控…");
    try {
      const d = await api("/api/simulate", { method: "POST", body: { preset: "outage", mode: "retry_always", count: 6 } });
      const states = d.steps.map((s) => s.circuit_state).join(" → ");
      setDrillStatus("演练完成，状态轨迹：" + states + "。后台探针将继续推进恢复流程。");
      toast("连续失败演练完成，当前状态：" + d.circuit.effective_state);
      await load();
    } catch (err) { setDrillStatus("演练失败：" + err.message); toast(err.message, true); }
    finally { btn.disabled = false; }
  });

  $("drill-recover").addEventListener("click", async (e) => {
    const btn = e.currentTarget; btn.disabled = true;
    setDrillStatus("恢复演练：Mock 切回正常，正在驱动冷却 + 稳定窗口（最多 25s）…");
    try {
      const d = await api("/api/simulate", { method: "POST", body: { preset: "recover" } });
      setDrillStatus("恢复演练结束，最终状态：" + d.circuit.effective_state +
        "（稳定成功 " + d.circuit.stable_successes + "/" + d.circuit.config.stable_min_requests + "）");
      toast("恢复演练完成：" + d.circuit.effective_state);
      await load();
    } catch (err) { setDrillStatus("恢复演练失败：" + err.message); toast(err.message, true); }
    finally { btn.disabled = false; }
  });

  $("circuit-reset").addEventListener("click", async () => {
    try {
      await api("/api/circuit/reset", { method: "POST" });
      toast("断路器已重置为闭合");
      await load();
    } catch (e) { toast(e.message, true); }
  });

  $("circuit-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await api("/api/circuit/config", {
        method: "POST",
        body: {
          degrade_after: Number($("cfg-degrade").value),
          pause_after: Number($("cfg-pause").value),
          cooldown_seconds: Number($("cfg-cooldown").value),
          stable_window_seconds: Number($("cfg-stable-window").value),
          stable_min_requests: Number($("cfg-stable-min").value)
        }
      });
      toast("恢复参数已应用");
      load();
    } catch (err) { toast("参数保存失败：" + err.message, true); }
  });

  $("cfg-default").addEventListener("click", async () => {
    $("cfg-degrade").value = 3; $("cfg-pause").value = 5;
    $("cfg-cooldown").value = 3; $("cfg-stable-window").value = 4; $("cfg-stable-min").value = 2;
    $("circuit-form").requestSubmit();
  });

  load();
  setInterval(load, 1500);
  setInterval(tickCountdowns, 1000);
})();
