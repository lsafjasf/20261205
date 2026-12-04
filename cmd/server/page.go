package main

import "fmt"

// renderPage is the streaming render page. It consumes the SSE stream,
// appends confirmed blocks as they arrive, keeps confirmed content on
// interruption, and offers a resume button wired to the checkpoint.
const renderPage = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>流式 Markdown 渲染</title>
<style>
  body { font-family: system-ui, sans-serif; max-width: 760px; margin: 2rem auto; padding: 0 1rem; }
  #status { padding: .5rem .75rem; border-radius: 6px; background: #eef; margin-bottom: 1rem; }
  #status.err { background: #fee; }
  #status.ok { background: #efe; }
  pre { background: #f6f8fa; padding: .75rem; border-radius: 6px; overflow-x: auto; }
  table { border-collapse: collapse; }
  th, td { border: 1px solid #ccc; padding: .3rem .6rem; }
  blockquote { border-left: 4px solid #ccc; margin-left: 0; padding-left: 1rem; color: #555; }
  button { padding: .4rem 1rem; }
</style>
</head>
<body>
<h1>流式 Markdown 渲染</h1>
<div id="status">连接中…</div>
<p>
  <button id="start">开始流式渲染</button>
  <button id="resume" hidden>断点续传</button>
  <button id="reset">重置</button>
</p>
<div id="blocks"></div>
<script>
const statusEl = document.getElementById("status");
const blocksEl = document.getElementById("blocks");
const resumeBtn = document.getElementById("resume");
let es = null;

function setStatus(text, cls) {
  statusEl.textContent = text;
  statusEl.className = cls || "";
}
function appendBlock(html) {
  const div = document.createElement("div");
  div.innerHTML = html;
  blocksEl.appendChild(div);
}
function openStream(url) {
  if (es) es.close();
  es = new EventSource(url);
  es.addEventListener("block", (e) => {
    appendBlock(JSON.parse(e.data).html);
  });
  es.addEventListener("restore", (e) => {
    const d = JSON.parse(e.data);
    blocksEl.innerHTML = "";
    d.blocks.forEach(appendBlock);
    setStatus("已恢复断流前确认内容（offset=" + d.offset + "），继续接收…");
  });
  es.addEventListener("interrupted", (e) => {
    es.close();
    const d = JSON.parse(e.data);
    setStatus("流已中断：已确认内容保留至 offset=" + d.offset + "，可断点续传。", "err");
    resumeBtn.hidden = false;
  });
  es.addEventListener("done", (e) => {
    es.close();
    const d = JSON.parse(e.data);
    setStatus("渲染完成，共确认 " + d.offset + " 字节。", "ok");
    resumeBtn.hidden = true;
  });
  es.onerror = () => setStatus("连接异常", "err");
}
document.getElementById("start").onclick = () => {
  blocksEl.innerHTML = "";
  setStatus("流式接收中…");
  openStream("/stream?cut=12"); // mock 在第 12 个包后模拟断流
};
resumeBtn.onclick = () => {
  resumeBtn.hidden = true;
  setStatus("续传中…");
  openStream("/stream?resume=1");
};
document.getElementById("reset").onclick = () => {
  blocksEl.innerHTML = "";
  setStatus("流式接收中…");
  openStream("/stream");
};
</script>
</body>
</html>
`

// snapshotHTML renders a standalone, static HTML page of confirmed blocks.
func snapshotHTML(body string, done bool) string {
	state := "中断（仅含已确认内容）"
	if done {
		state = "完成"
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>流式渲染快照</title>
<style>
  body { font-family: system-ui, sans-serif; max-width: 760px; margin: 2rem auto; padding: 0 1rem; }
  pre { background: #f6f8fa; padding: .75rem; border-radius: 6px; overflow-x: auto; }
  table { border-collapse: collapse; }
  th, td { border: 1px solid #ccc; padding: .3rem .6rem; }
  blockquote { border-left: 4px solid #ccc; margin-left: 0; padding-left: 1rem; color: #555; }
</style>
</head>
<body>
<h1>流式渲染快照</h1>
<p>状态：%s</p>
%s
</body>
</html>
`, state, body)
}
