(function () {
  const uploadForm = document.getElementById("uploadForm");
  const dropZone = document.getElementById("dropZone");
  const attachment = document.getElementById("attachment");
  const dropTitle = document.getElementById("dropTitle");
  const dropHint = document.getElementById("dropHint");
  const formStatus = document.getElementById("formStatus");
  const uploadButton = document.getElementById("uploadButton");
  const toast = document.getElementById("toast");

  function showToast(message, isError) {
    if (!toast) return;
    toast.textContent = message;
    toast.classList.toggle("error", Boolean(isError));
    toast.hidden = false;
    window.clearTimeout(showToast.timer);
    showToast.timer = window.setTimeout(function () {
      toast.hidden = true;
    }, 4200);
  }

  function setStatus(message, kind) {
    if (!formStatus) return;
    formStatus.textContent = message || "";
    formStatus.classList.toggle("error", kind === "error");
    formStatus.classList.toggle("active", kind === "active");
  }

  function describeFile(file) {
    if (!file || !dropTitle || !dropHint) return;
    dropTitle.textContent = file.name;
    dropHint.textContent = Math.max(1, Math.round(file.size / 1024)) + " KB · 等待隔离扫描";
  }

  if (attachment) {
    attachment.addEventListener("change", function () {
      describeFile(attachment.files[0]);
    });
  }

  if (dropZone) {
    ["dragenter", "dragover"].forEach(function (name) {
      dropZone.addEventListener(name, function (event) {
        event.preventDefault();
        dropZone.classList.add("dragging");
      });
    });
    ["dragleave", "drop"].forEach(function (name) {
      dropZone.addEventListener(name, function (event) {
        event.preventDefault();
        dropZone.classList.remove("dragging");
      });
    });
    dropZone.addEventListener("drop", function (event) {
      const files = event.dataTransfer && event.dataTransfer.files;
      if (!files || !files.length || !attachment) return;
      const transfer = new DataTransfer();
      transfer.items.add(files[0]);
      attachment.files = transfer.files;
      describeFile(files[0]);
    });
  }

  if (uploadForm) {
    uploadForm.addEventListener("submit", async function (event) {
      event.preventDefault();
      if (!attachment || !attachment.files.length) {
        setStatus("请先选择一个附件。", "error");
        return;
      }
      const file = attachment.files[0];
      if (file.size > 20 * 1024 * 1024) {
        setStatus("附件超过 20 MB 限制。", "error");
        return;
      }
      uploadButton.disabled = true;
      setStatus("正在写入隔离区并执行扫描…", "active");
      try {
        const response = await fetch(uploadForm.action, {
          method: "POST",
          body: new FormData(uploadForm),
          headers: {"Accept": "application/json"}
        });
        const payload = await response.json().catch(function () { return {}; });
        if (!response.ok) {
          throw new Error(payload.error || "上传失败");
        }
        setStatus(payload.context_eligible ? "扫描通过，正在打开复核页…" : "扫描完成并已阻断，正在打开复核页…", "active");
        showToast("扫描结论已写入 records.json");
        window.setTimeout(function () {
          window.location.assign("/attachments/" + encodeURIComponent(payload.id));
        }, 650);
      } catch (error) {
        uploadButton.disabled = false;
        setStatus(error.message || "上传失败，请重试。", "error");
        showToast(error.message || "上传失败", true);
      }
    });
  }

  const copyButton = document.querySelector("[data-copy]");
  if (copyButton) {
    copyButton.addEventListener("click", async function () {
      const value = copyButton.getAttribute("data-copy") || "";
      try {
        await navigator.clipboard.writeText(value);
        showToast("隔离位置已复制");
      } catch (error) {
        showToast("复制失败，请手动选择路径", true);
      }
    });
  }

  const jsonButton = document.getElementById("loadJson");
  const jsonPanel = document.getElementById("jsonPanel");
  if (jsonButton && jsonPanel) {
    jsonButton.addEventListener("click", async function () {
      jsonButton.disabled = true;
      try {
        const response = await fetch(jsonButton.getAttribute("data-url"), {headers: {"Accept": "application/json"}});
        if (!response.ok) throw new Error("读取记录失败");
        const payload = await response.json();
        jsonPanel.textContent = JSON.stringify(payload, null, 2);
        jsonPanel.hidden = false;
        jsonButton.textContent = "重新读取";
      } catch (error) {
        showToast(error.message, true);
      } finally {
        jsonButton.disabled = false;
      }
    });
  }
}());
