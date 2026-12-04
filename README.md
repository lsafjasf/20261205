# 附件生命周期服务（Go 1.24 标准库）

面向上传附件的生命周期与清理服务：附件依次经过 **上传 → 解析 → 索引 → 引用
→ 待清理 → 删除/取消**，仍被回答或任务引用的文件不会被删除。服务只使用 Go
1.24 标准库，无第三方依赖、无外部解析或模型调用。

## 运行

```bash
go test ./...
go run .                       # http://127.0.0.1:18054
go run . -demo                 # 生成 artifacts/lifecycle-demo 下的可回放结果
```

可选参数：

```bash
go run . -addr :18054 -store data/store -objects data/objects
```

页面入口：

- `GET /`：附件列表与配额摘要
- `GET /attachments/{id}`：由不可变事件、引用复核和配额记录渲染的生命周期页
- `GET /api/attachments/{id}/replay`：同一份页面数据对应的可回放 JSON

## 需求与实现对应

| 需求 | 实现 |
| --- | --- |
| 解析、索引、引用、待清理状态 | `internal/model` 定义状态与事件；`internal/lifecycle` 串行执行状态迁移，并追加不可变事件 |
| 被回答或任务引用的文件不能删除 | `ProcessCleanup` 在删除前于同一临界区重新读取全部 live reference；有引用则记录 `kept` 并回到 `referenced` |
| Go 1.24 标准库服务 | `go.mod` 仅声明 `go 1.24`；HTTP、模板、JSON、文件存储均使用标准库 |
| 解析失败样例来自本地 mock | `internal/mocksample/samples.json` 通过 `//go:embed` 打包；`broken.pdf` 确定性返回 `mock sample: truncated PDF header` |
| 取消上传清理临时对象 | `CancelUpload` 删除 `tmp/<id>.upload`、blob 与 index，并写入一次性 `release` 配额记录 |
| 失败恢复不重复占用配额 | 配额记录按 `operation_id` 幂等；启动时 `recoverLedger` 从操作账本重建 `used_bytes`，重复 reserve/commit/release 不会重复计数 |
| 生命周期页来自可回放结果 | `Replay` 快照同时用于 `/attachments/{id}` 和 `lifecycle-replay.json`；页面不读取实时隐藏状态 |
| 清理前复核引用状态 | 每次 `Cleanup`/`DELETE` 都先进入 `pending_cleanup`，再由 `ProcessCleanup` 生成 `reference_checks` 证据 |
| 复核与配额记录留存 JSON | 引用和复核写入 `references.json`；配额账本写入 `quota.json`；附件与事件写入 `attachments.json`。每个文件使用临时文件 + rename 原子替换 |

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/health`、`/api/health` | 健康检查与配额摘要 |
| `GET` | `/api/attachments` | 附件列表、live reference 数量与配额 |
| `POST` | `/api/attachments` | 创建上传并预留配额；相同 `operation_id` 幂等 |
| `GET` | `/api/attachments/{id}` | 附件、当前引用与配额 |
| `GET` | `/api/attachments/{id}/replay` | 完整回放快照 |
| `POST` | `/api/attachments/{id}/complete` | 临时对象提升为 blob，进入 `parsing` |
| `POST` | `/api/attachments/{id}/parse` | 使用本地 mock 解析；失败返回 `422` 并进入 `pending_cleanup` |
| `POST` | `/api/attachments/{id}/index` | 索引就绪，进入 `referencing` |
| `POST` | `/api/attachments/{id}/references` | 添加 `answer` 或 `task` 引用 |
| `DELETE` | `/api/attachments/{id}/references/{refID}` | 移除引用并根据剩余引用重算状态 |
| `POST` | `/api/attachments/{id}/cleanup` | 排队并复核清理；有 live reference 时返回 `409` |
| `DELETE` | `/api/attachments/{id}` | 上传中取消；其他状态走引用复核清理；有引用时返回 `409` |
| `POST` | `/api/attachments/{id}/cancel` | 取消上传、清理临时对象并释放配额 |
| `GET` | `/api/quota` | 配额摘要与完整幂等账本 |
| `GET` | `/api/references` | live references 与全部引用复核历史 |

创建上传示例：

```bash
curl -sS -X POST http://127.0.0.1:18054/api/attachments \
  -H 'content-type: application/json' \
  -d '{"operation_id":"demo-ref-main","filename":"research-notes.txt","content_type":"text/plain","size":64}'
```

## 状态机

```text
uploading --complete--> parsing --parse ok--> indexing --index--> referencing
                                 \--parse fail--> pending_cleanup
referencing --reference_added--> referenced
referenced/referencing --cleanup_requested--> pending_cleanup
pending_cleanup --recheck refs found--> referenced   (cleanup_kept)
pending_cleanup --recheck no refs--> deleted         (cleanup_deleted)
uploading --cancel--> cancelled
```

附件元数据保留在 `deleted`/`cancelled` 终态，便于回放；blob、index 和临时对象会被
物理删除。引用复核记录会保存当时命中的完整引用快照，即使之后引用已被移除。

## 持久化与恢复

默认目录：

```text
data/store/attachments.json   附件 + 全局有序事件
data/store/references.json    live references + reference_checks
data/store/quota.json         限额 + reserve/commit/release 幂等账本
data/objects/tmp/..., blobs/..., indexes/...
```

每条配额记录使用稳定 ID，例如 `reserve:<operation_id>`、`commit:<operation_id>`、
`release:<operation_id>`。启动时服务根据账本重建 `used_bytes`，忽略重复 ID 与
重复操作动作，因此进程中断后重试不会重复占用配额。

## 可回放结果

`go run . -demo` 使用固定时钟和稳定 ID 生成：

```text
artifacts/lifecycle-demo/lifecycle.html
artifacts/lifecycle-demo/lifecycle-replay.json
artifacts/lifecycle-demo/store/{attachments,references,quota}.json
```

演示覆盖三条路径：两条 live reference 阻止删除 → 引用移除后复核删除；本地 mock
解析失败进入待清理；用户取消上传后临时对象清理与配额释放。

## 测试

```bash
go test ./...
go test -race ./...
go vet ./...
```

测试覆盖引用守卫删除、引用移除后的状态重算、取消临时对象清理、幂等 reserve/commit、
启动账本恢复、解析失败 fixture、HTTP 全流程、回放 JSON 与页面渲染。
