# AI 数据留存服务

基于 Go 1.24 标准库的 AI 数据留存与清除服务。会话、提示词、附件和评测样本使用四套独立期限；到期数据按批次清除，清除前同步失效并复查本地缓存 mock；法律保留只暂停未来删除，不能恢复已清除内容。所有生命周期操作写入审计日志，并提供只读档案页。

## 运行

要求 Go 1.24 或更高版本，无第三方依赖。

```bash
go run ./cmd/retentiond -addr 127.0.0.1:8080 -data ./data
```

打开 <http://127.0.0.1:8080/archive> 查看档案页。可选周期清理：

```bash
go run ./cmd/retentiond -addr 127.0.0.1:8080 -data ./data -cleanup-every 1h
```

一次性清理或查看策略：

```bash
go run ./cmd/retentiond cleanup -data ./data -actor batch-job
go run ./cmd/retentiond policy -data ./data
go run ./cmd/retentiond archive -data ./data
```

## 留存策略

默认期限：

| 数据类型 | `kind` | 默认期限 |
| --- | --- | --- |
| 会话 | `session` | 90 天 |
| 提示词 | `prompt` | 30 天 |
| 附件 | `attachment` | 7 天 |
| 评测样本 | `eval_sample` | 180 天 |

`batch_size` 默认 25，最大 500。期限通过 `time.Time` 和标准库 `time.Duration` 计算，到期时间固定写入记录。修改策略后，所有未清除记录的到期时间和留存天数会按新策略重新计算。

```bash
curl -s -X PUT http://127.0.0.1:8080/api/policy \
  -H 'Content-Type: application/json' \
  -H 'X-Actor: privacy-admin' \
  -d '{"session_days":60,"prompt_days":14,"attachment_days":3,"eval_sample_days":365,"batch_size":10}'
```

支持部分字段更新。请求头 `X-Actor` 用于审计归属，不是身份认证。

## 记录与清理

创建记录；`created_at` 支持 RFC3339 或 `YYYY-MM-DD`：

```bash
curl -s -X POST http://127.0.0.1:8080/api/records \
  -H 'Content-Type: application/json' \
  -H 'X-Actor: ingest' \
  -d '{"id":"conv-001","kind":"session","subject_id":"user-42","created_at":"2024-01-01","content":"transcript","metadata":{"source":"chat"}}'
```

触发同步清理：

```bash
curl -s -X POST http://127.0.0.1:8080/api/cleanup \
  -H 'X-Actor: retention-worker'
```

清理过程：

1. 锁定服务，收集已到期且没有有效法律保留的记录。
2. 按 `batch_size` 分片，为每批写入 `running` 批次记录。
3. 从 `cache_mock.json` 读取缓存、删除对应键、原子写回。
4. 再次读取本地 mock，确认所有键均已消失；失败则不清除业务内容。
5. 将内容置空并保留墓碑元数据，批次标记为 `completed`，同步写入审计日志。

批次记录包含 `cache_invalidated` 和 `cache_verified`，两者只有在写后复查成功时才是 `true`。缓存复查失败时，批次标记为 `failed`，记录保持原始内容和 `active` 状态，遵循失败关闭原则。

## 法律保留

```bash
curl -s -X POST http://127.0.0.1:8080/api/holds \
  -H 'Content-Type: application/json' \
  -H 'X-Actor: legal-team' \
  -d '{"record_id":"conv-001","reason":"case-2026-017","created_by":"legal-team"}'
```

释放保留：

```bash
curl -s -X POST http://127.0.0.1:8080/api/holds/HOLD_ID/release \
  -H 'Content-Type: application/json' \
  -d '{"released_by":"legal-team"}'
```

有效法律保留会使该记录跳过清理。释放仅允许下一次清理继续处理，不会删除或恢复内容。对已清除记录新建保留请求返回 HTTP `409` 和 `already_purged`，并记录拒绝审计；没有恢复已清除内容的接口。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/archive` | 只读档案页 |
| `GET` | `/archive/{id}` | 只读记录详情 |
| `GET` | `/healthz` | 健康检查 |
| `GET` / `PUT` | `/api/policy` | 查询或部分更新策略 |
| `GET` / `POST` | `/api/records` | 列表或创建记录 |
| `GET` | `/api/records/{id}` | 读取记录；已清除记录的 `content` 为空 |
| `GET` | `/api/archive` | 档案投影 JSON |
| `GET` | `/api/archive/{id}` | 单条档案投影 JSON |
| `POST` | `/api/cleanup` | 同步执行到期清理 |
| `GET` | `/api/cleanup/batches` | 查询删除批次 |
| `GET` / `POST` | `/api/holds` | 查询或创建法律保留 |
| `POST` | `/api/holds/{id}/release` | 释放法律保留 |
| `DELETE` | `/api/holds/{id}` | 释放法律保留 |
| `GET` | `/api/audit?limit=100` | 查询最近审计事件 |

档案页和 `/api/archive` 只展示元数据、状态和保留信息，不返回原始内容。已清除记录仍可作为墓碑供审计与档案读取。

## 持久化文件

默认位于 `./data`，所有 JSON 文件使用原子替换写入，审计日志追加并同步到磁盘：

| 文件 | 内容 |
| --- | --- |
| `policy.json` | 四类留存期限与批量大小 |
| `records.json` | 记录内容、到期时间和清除墓碑 |
| `legal_holds.json` | 法律保留完整历史与状态 |
| `deletion_batches.json` | 每批删除清单、分类计数和缓存验证结果 |
| `audit.jsonl` | 逐行追加的审计事件，含序号、操作者、结果和对象 ID |
| `cache_mock.json` | 本地缓存 mock；清理时真实读取和写后复查 |

审计覆盖策略更新、记录创建、保留创建/释放/拒绝、批次开始/完成/失败、缓存失效验证、清理汇总和档案读取。服务为单进程、JSON 文件存储设计，所有变更由互斥锁串行化。

## 测试

```bash
go test ./... -race
go vet ./...
```

测试覆盖四类独立期限、策略重算、分批清理、缓存写后验证、缓存失败时不删除、法律保留暂停与释放、已清除内容不可恢复、JSON 重启恢复、审计完整性，以及档案页不泄露原始内容。
