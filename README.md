# 多模态对话 · 统一消息流（Go 1.24 标准库）

文字、附件和工具结果按**到达顺序**进入同一条消息流；附件解析在本地 mock 中完成；
部分附件失败时进入可恢复状态，重试只补失败片段，重复附件按内容指纹合并，绝不产生
重复上下文。失败附件与去重结果分别留档到 JSON 文件，并提供可读的对话网页。

仅依赖 Go 1.24 标准库（`net/http` 方法路由、SSE、`embed`、泛型、`crypto/sha256` 等）。

## 运行

```bash
# 跑演示场景（flaky 恢复 / 永久失败 / 跨消息去重 / 重试合并 / 工具结果）
go run ./cmd/mmchat -mode demo -data runtime

# 演示 + 启动对话页（端口被占用时用 -addr 换一个）
go run ./cmd/mmchat -mode both -addr :39177 -data runtime

# 测试（含竞态检测）
go test -race ./...
```

## 对话页与接口

| 路径 | 说明 |
| --- | --- |
| `GET /` | 对话页：消息片段、附件状态徽标、失败片段重试按钮、右侧实时事件流 |
| `GET /api/stream` | SSE，先回放历史事件再推送实时事件，事件带全局递增序号 |
| `GET /api/messages` | 消息与片段状态 JSON |
| `POST /api/messages/{id}/retry` | 仅重试该消息仍失败的附件片段 |
| `GET /api/archives/failures` | 失败附件留档 JSON |
| `GET /api/archives/dedup` | 附件去重留档 JSON |

## 关键设计

- **统一有序消息流**：`internal/stream` 用互斥锁在发布点分配单调序号，文字、附件
  状态变更、工具结果都经 `Publish` 进入同一流；并发生产者按获取锁的先后确定到达顺序，
  `Subscribe` 先快照回放再订阅实时事件，两段不重叠。
- **本地 mock 解析**：`attachment.MockParser` 模拟解析延迟，支持 `ok / flaky / broken`
  三种确定性模式；flaky 首次失败、再次尝试成功，用于演示可恢复状态。
- **可恢复的部分失败**：附件状态机为
  `pending → parsed | failed → retrying → recovered | failed`；
  消息级状态汇总为 `complete / recovered / partial-failed`。
- **只补失败部分**：`Engine.Retry` 只遍历 `FailedParts()`，已成功片段不会被重新解析，
  返回 `retried/recovered/merged/stillBad` 计数。
- **附件去重与重试合并**：以附件内容的 SHA-256 为指纹，`DedupTable` 只保留首次出现者；
  重复附件在解析前即被标记 `dedupped`（零次解析、不新增片段）。重试时重新上传的同内容
  附件并入原失败片段并写入去重留档，不会追加新片段或产生重复上下文。
- **JSON 留档**：`internal/archive` 是泛型追加式 JSON 数组，互斥保护 + 临时文件 rename
  原子替换。输出文件：
  - `runtime/failed_attachments.json`：每次解析失败（含重试再失败）
  - `runtime/attachment_dedup.json`：首次登记、跨消息去重、重试合并全部记录

## 目录结构

```
cmd/mmchat            演示与 HTTP 服务入口
internal/stream       统一有序事件流（fan-in / 快照 / SSE 订阅）
internal/attachment   附件模型、内容指纹、本地 mock 解析器、去重表
internal/archive      泛型原子追加 JSON 留档
internal/engine       消息编排、部分重试、重试合并、状态汇总
internal/server       对话页、SSE、重试与留档接口（模板内嵌）
internal/app          依赖装配
```
