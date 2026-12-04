// Error-budget page controller.
(function () {
  const { api, esc, fmtTime, fmtNum, pct, toast, categoryTag, eventTag, CATEGORY_META } = window.EB;
  const $ = (id) => document.getElementById(id);
  let refreshTimer = null;

  function renderBudget(d) {
    const b = d.budget;
    $("stat-total").textContent = fmtNum(b.total);
    $("stat-received").textContent = "含断路器拦截 " + fmtNum(b.circuit_rejects);
    $("stat-avail").textContent = b.total ? pct(b.availability_overall, 2) : "–";
    $("stat-avail-slo").textContent = "SLO 口径（剔除取消）" +
      (b.total ? pct(b.availability_slo, 2) : "–") + " · 目标 " + pct(b.slo_target, 0);
    $("stat-budget").textContent = fmtNum(b.budget_consumed) + " / " + fmtNum(b.budget_allowed, 2);
    const pill = $("budget-pill");
    pill.className = "pill " + b.budget_status;
    pill.textContent = { healthy: "预算健康", warning: "消耗偏快", exhausted: "预算耗尽" }[b.budget_status] || b.budget_status;
    $("burn-text").textContent = " 燃烧率 " + pct(Math.min(b.burn_ratio, 9.99), 0);
    $("stat-recovered").textContent = fmtNum(b.retry_recovered);
    $("stat-degraded").textContent = "降级兜底 " + fmtNum(b.degraded_served) +
      " 次 · 拦截 " + fmtNum(b.circuit_rejects) + " 次";

    const consumed = b.categories.reduce((sum, c) => sum + (c.budget_units || 0), 0);
    const bar = $("budget-bar");
    const legend = $("budget-legend");
    bar.innerHTML = "";
    legend.innerHTML = "";
    b.categories.forEach((c) => {
      const meta = CATEGORY_META[c.category] || { color: "#64748b", label: c.label };
      const share = consumed > 0 ? (c.budget_units / consumed) * 100 : 0;
      if (c.budget_units > 0) {
        const seg = document.createElement("span");
        seg.style.width = share + "%";
        seg.style.background = meta.color;
        seg.title = c.label + "：" + c.budget_units + " 预算单位";
        bar.appendChild(seg);
      }
      const item = document.createElement("span");
      item.innerHTML = '<i style="background:' + meta.color + '"></i>' +
        esc(c.label) + " " + fmtNum(c.budget_units) + " 单位 / " + fmtNum(c.terminal) + " 终端失败";
      legend.appendChild(item);
    });
    if (consumed === 0) {
      bar.innerHTML = '<span style="width:100%;background:linear-gradient(90deg,#1e2a5e,#27356f)"></span>';
      legend.innerHTML = '<span class="muted">暂无预算消耗</span>';
    }

    const rows = $("category-rows");
    rows.innerHTML = b.categories.map((c) => {
      const meta = CATEGORY_META[c.category] || { color: "#64748b" };
      return "<tr>" +
        '<td><div class="cat-name"><span class="cat-chip" style="background:' + meta.color + '"></span>' +
        esc(c.label) + '</div></td>' +
        '<td class="num">' + fmtNum(c.terminal) + '</td>' +
        '<td class="num">' + fmtNum(c.events) + '</td>' +
        '<td class="num">' + fmtNum(c.retry_attempts) + '</td>' +
        '<td class="num">' + (c.budget_units ? '<strong>' + fmtNum(c.budget_units) + "</strong>" : "0") + '</td>' +
        '<td class="num">' + (c.impact_pp > 0 ? '<span style="color:' + meta.color + '">' +
          c.impact_pp.toFixed(2) + " pp</span>" : "–") + "</td>" +
        '<td class="num">' + (c.budget_percent > 0 ? c.budget_percent.toFixed(1) + "%" : "–") + "</td>" +
        '<td class="muted" style="max-width:340px">' + esc(c.note) + "</td>" +
        "</tr>";
    }).join("");

    $("impact-list").innerHTML = (b.impact_summary || []).map((t) =>
      '<div class="suggestion info"><div class="icon">📈</div><div><p style="margin:0;color:var(--text)">' +
      esc(t) + "</p></div></div>").join("");

    const sugg = d.suggestions || [];
    $("suggestion-list").innerHTML = sugg.length ? sugg.map((s) =>
      '<div class="suggestion ' + esc(s.severity) + '"><div class="icon">' +
      ({ critical: "🚨", warning: "⚠️", info: "ℹ️" }[s.severity] || "•") +
      '</div><div><h3>' + esc(s.title) + '</h3><p>' + esc(s.detail) +
      '</p><div class="action">建议：' + esc(s.action) + "</div></div></div>").join("")
      : '<p class="muted">暂无建议。</p>';

    $("event-feed").innerHTML = (b.recent || []).map((ev) =>
      '<div class="feed-item"><span class="feed-time">' + fmtTime(ev.time) + "</span>" +
      eventTag(ev) + '<span>' + esc(ev.message) +
      (ev.scenario && ev.scenario !== "probe" ? ' <span class="muted mono">[' + esc(ev.scenario) + "]</span>" : "") +
      "</span></div>").join("") || '<p class="muted">暂无事件</p>';
  }

  async function load() {
    try {
      const d = await api("/api/budget");
      renderBudget(d);
      const h = await api("/api/healthz");
      $("go-version").textContent = h.go || "1.24";
    } catch (e) {
      toast("加载预算数据失败：" + e.message, true);
    }
  }

  async function runScenario(scenario, btn) {
    const old = btn ? btn.disabled : false;
    if (btn) btn.disabled = true;
    try {
      const d = await api("/api/invoke", { method: "POST", body: { scenario } });
      const r = d.result;
      if (d.outcome === "rejected") {
        toast("请求被断路器拦截：" + d.reason, true);
      } else if (d.degraded) {
        toast("已由本地降级兜底响应（" + d.circuit_state + "）");
      } else if (r && r.outcome === "success") {
        toast("✅ " + (r.label || scenario) + " 成功" +
          (r.retries > 0 ? "（重试 " + r.retries + " 次恢复）" : "") + "，" + r.latency_ms + "ms");
      } else {
        const label = r && r.category ? CATEGORY_META[r.category] ? CATEGORY_META[r.category].label : r.category : "失败";
        toast("⚠️ 已记录类型：" + label + "（" + (r && r.latency_ms) + "ms）");
      }
      await load();
    } catch (e) {
      toast("执行失败：" + e.message, true);
    } finally {
      if (btn) btn.disabled = old;
    }
  }

  async function runMixed(btn) {
    btn.disabled = true;
    const report = $("drill-report");
    report.classList.remove("hidden");
    report.innerHTML = '<div class="muted">演练执行中（真实经过重试/超时/Schema/取消路径）…</div>';
    try {
      const d = await api("/api/simulate", { method: "POST", body: { preset: "mixed" } });
      report.innerHTML = "<strong>全类型演练报告</strong><div class='divider'></div>" +
        d.steps.map((step, i) => {
          const r = step.result;
          const cat = r && r.category ? r.category : (step.degraded ? "" : null);
          const tag = step.outcome === "rejected"
            ? '<span class="tag schema">拦截</span>'
            : step.degraded
              ? '<span class="tag sys">降级</span>'
              : window.EB.eventTag({ kind: "terminal", category: cat });
          const detail = r ? (r.label || r.scenario) + " · " + r.attempts + " 次尝试 · " + r.latency_ms + "ms"
            : esc(step.reason || step.outcome);
          return '<div class="drill-step"><span class="muted mono">#' + (i + 1) + "</span>" + tag +
            "<span>" + esc(detail) + "</span></div>";
        }).join("");
      toast(d.message || "演练完成");
      renderBudget({ budget: d.budget, suggestions: [] });
      const full = await api("/api/budget");
      renderBudget(full);
    } catch (e) {
      report.innerHTML = '<span style="color:#fca5a5">演练失败：' + esc(e.message) + "</span>";
      toast("演练失败：" + e.message, true);
    } finally {
      btn.disabled = false;
    }
  }

  document.querySelectorAll("[data-scenario]").forEach((btn) => {
    btn.addEventListener("click", () => {
      if (btn.id === "btn-mixed") runMixed(btn);
      else runScenario(btn.dataset.scenario, btn);
    });
  });
  $("btn-clear").addEventListener("click", async () => {
    if (!confirm("清空台账并重置断路器与 Mock 配置？人工覆盖文件不受影响。")) return;
    try {
      await api("/api/reset", { method: "POST" });
      $("drill-report").classList.add("hidden");
      toast("台账已清空");
      load();
    } catch (e) { toast(e.message, true); }
  });

  $("auto-refresh").addEventListener("change", (e) => {
    if (e.target.checked) { refreshTimer = setInterval(load, 2000); }
    else { clearInterval(refreshTimer); refreshTimer = null; }
  });

  load();
  refreshTimer = setInterval(load, 2000);
})();
