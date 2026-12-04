"use strict";

function collectEditor() {
  state.current.goal = $("goalInput").value.trim();
  return { goal: state.current.goal, dimensions: state.current.dimensions };
}

async function onCandidate() {
  try {
    const candidate = await api(`/api/tasks/${state.task.id}/candidate`, {
      method: "POST",
      body: JSON.stringify({
        goal: $("goalInput").value.trim() || state.task.goal,
        sampleIds: state.samples.map((s) => s.id),
      }),
    });
    state.current = {
      id: null,
      taskId: state.task.id,
      version: 0,
      goal: candidate.goal,
      dimensions: candidate.dimensions,
      status: "draft",
      issues: [],
    };
    state.editingId = null;
    renderEditor();
    renderHistory();
    toast(candidate.unboundSamples && candidate.unboundSamples.length
      ? `已生成候选，其中 ${candidate.unboundSamples.length} 个样例未被自动绑定，可手动绑定`
      : "本地 Mock 已生成分级评分候选");
  } catch (err) {
    toast(err.message, true);
  }
}

async function onNewVersion() {
  const base = state.current;
  if (!base) return;
  state.current = JSON.parse(JSON.stringify(base));
  state.current.id = null;
  state.current.version = 0;
  state.current.status = "draft";
  state.current.issues = [];
  state.editingId = null;
  state.judgments = [];
  renderEditor();
  renderHistory();
  toast("已复制当前规则为新草稿，可修改后发布为新版本");
}

async function onSave() {
  try {
    const payload = collectEditor();
    let saved;
    if (state.editingId) {
      saved = await api(`/api/rubrics/${state.editingId}`, {
        method: "PUT", body: JSON.stringify(payload),
      });
    } else {
      saved = await api(`/api/tasks/${state.task.id}/rubrics`, {
        method: "POST", body: JSON.stringify(payload),
      });
    }
    toast("草稿已保存");
    await refreshAfterChange(saved.id);
  } catch (err) {
    toast(err.message, true);
  }
}

async function onValidate() {
  try {
    if (!state.editingId) {
      const saved = await persistDraft();
      await refreshAfterChange(saved.id);
    }
    const result = await api(`/api/rubrics/${state.editingId}/validate`, { method: "POST" });
    state.current.issues = result.issues;
    renderIssues(result.issues);
    toast(result.hasErrors ? "发现阻断发布的错误" : "检查完成");
  } catch (err) {
    toast(err.message, true);
  }
}

async function persistDraft() {
  const payload = collectEditor();
  if (state.editingId) {
    return api(`/api/rubrics/${state.editingId}`, {
      method: "PUT", body: JSON.stringify(payload),
    });
  }
  return api(`/api/tasks/${state.task.id}/rubrics`, {
    method: "POST", body: JSON.stringify(payload),
  });
}

async function onPublish() {
  try {
    if (!state.editingId) {
      const saved = await persistDraft();
      await refreshAfterChange(saved.id);
    } else {
      const saved = await persistDraft();
      state.current = saved;
    }
    const result = await api(`/api/rubrics/${state.editingId}/publish`, { method: "POST" });
    renderPublishResult(result);
    toast(`v${result.published.version} 已发布`);
    await reloadRubrics();
    await openRubric(result.published.id);
    renderPublishResult(result);
    renderTaskMeta();
  } catch (err) {
    toast(err.message, true);
  }
}

function renderPublishResult(result) {
  const box = $("publishResult");
  box.classList.remove("hidden");
  const reused = result.reusedJudgments || [];
  box.innerHTML = `
    <strong>v${result.published.version} 发布结果</strong>
    <ul>
      <li>重跑受影响样本 ${result.recomputedSampleIds.length} 个：${
        result.recomputedSampleIds.map(esc).join("、") || "无"}</li>
      <li>沿用历史判定 ${reused.length} 个（未覆盖原记录）：${
        reused.map((x) => `${esc(x.sampleId)}←v${x.sourceVersion}`).join("、") || "无"}</li>
      <li>受影响维度：${(result.affectedDimensionIds || []).map(esc).join("、") || "无"}${
        result.goalChanged ? "；任务目标已变更，全部样本重跑" : ""}</li>
    </ul>`;
}

async function refreshAfterChange(id) {
  await reloadRubrics();
  await openRubric(id);
}

async function reloadRubrics() {
  state.rubrics = await api(`/api/tasks/${state.task.id}/rubrics`);
  renderVersions();
}

// ---------- sample dialog ----------

let dialogSampleId = null;

function openSampleDialog(id) {
  dialogSampleId = id || null;
  const dialog = $("sampleDialog");
  const sm = id ? state.samples.find((x) => x.id === id) : null;
  $("sampleDialogTitle").textContent = sm ? "编辑样例" : "新建样例";
  $("sampleTitle").value = sm ? sm.title : "";
  $("sampleKind").value = sm ? sm.kind : "positive";
  $("sampleContent").value = sm ? sm.content : "";
  $("sampleDeleteBtn").classList.toggle("hidden", !sm);
  dialog.showModal();
}

function bindSampleDialog() {
  const dialog = $("sampleDialog");
  $("addSampleBtn").addEventListener("click", () => openSampleDialog(null));

  $("sampleDeleteBtn").addEventListener("click", async () => {
    if (!dialogSampleId) return;
    try {
      await api(`/api/samples/${dialogSampleId}`, { method: "DELETE" });
      dialog.close();
      toast("样例已删除");
      await loadAll();
    } catch (err) {
      toast(err.message, true);
    }
  });

  $("sampleForm").addEventListener("submit", async (e) => {
    if (e.submitter && e.submitter.value === "cancel") return;
    e.preventDefault();
    const payload = {
      title: $("sampleTitle").value.trim(),
      kind: $("sampleKind").value,
      content: $("sampleContent").value.trim(),
    };
    try {
      if (dialogSampleId) {
        await api(`/api/samples/${dialogSampleId}`, {
          method: "PUT", body: JSON.stringify(payload),
        });
      } else {
        await api("/api/samples", { method: "POST", body: JSON.stringify(payload) });
      }
      dialog.close();
      toast("样例已保存");
      await loadAll();
    } catch (err) {
      toast(err.message, true);
    }
  });
}

function bindActions() {
  $("candidateBtn").addEventListener("click", onCandidate);
  $("newVersionBtn").addEventListener("click", onNewVersion);
  $("saveBtn").addEventListener("click", onSave);
  $("validateBtn").addEventListener("click", onValidate);
  $("publishBtn").addEventListener("click", onPublish);
}

loadAll().then(() => {
  bindActions();
  bindSampleDialog();
}).catch((err) => toast("初始化失败：" + err.message, true));
