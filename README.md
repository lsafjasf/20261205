# 20261205

Repository initialized for 20261205.

## 流式 Markdown 渲染（Go 1.24，仅标准库）

跨包到达的代码块、表格、引用会被完整确认后再渲染；断流时已确认段落与
断流位置（offset + tail）持久化到 JSON 检查点，支持断点续传。

```sh
go test ./...          # 跨包/断流续传测试
go run ./cmd/server    # 启动本地 mock 流式服务（默认 :8080）
```

- 打开 `http://localhost:8080/`：`开始流式渲染` 在第 12 个包后模拟断流，
  已确认内容保留，点击 `断点续传` 从检查点恢复。
- `GET /stream?cut=N`：第 N 个包后模拟断流；`GET /stream?resume=1`：续传。
- `GET /snapshot` 或 `go run ./cmd/server -gen out.html`：生成静态渲染页。
- 检查点文件：`artifacts/checkpoint.json`（`-ckpt` 可改）。
