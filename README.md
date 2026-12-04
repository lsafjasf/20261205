# 20261205

Repository initialized for 20261205.

## AI 会话导出工具（session-export）

纯 Go 1.24 标准库实现，无任何第三方依赖。

### 功能

- 导出 AI 会话：消息、引用、模型版本、工具调用、人工编辑摘要
- 敏感字段按权限级别（`full` / `internal` / `public`）脱敏
- 原始模型版本从本地 mock 服务（`internal/mockserver`）取得
- 导出期间会话发生变化时自动生成新快照（`snapshot-N.json`）
- 导入后引用仍可通过 `import_mapping.json` 定位原来源
- 生成脱敏策略预览页（`output/redaction_preview.html`）
- 人工编辑摘要存于 `data/human_edit_summaries.json`，导入映射存于 `output/import/import_mapping.json`

### 使用

```sh
# 一键演示：导出（模拟导出期间会话变更）→ 导入 → 生成预览页
go run ./cmd/session-export demo

# 分步执行
go run ./cmd/session-export export -level public -mutate
go run ./cmd/session-export import -bundle output/snapshot-1.json
go run ./cmd/session-export preview

# 测试
go test ./...
```

### 目录结构

- `cmd/session-export` — CLI 入口（export / import / preview / demo）
- `internal/session` — 会话数据模型与带版本号的并发安全存储
- `internal/redact` — 字段级脱敏策略表（预览页与导出共用）
- `internal/mockserver` — 本地 mock，提供原始模型版本
- `internal/export` — 导出器：快照、变更检测、重新快照
- `internal/importer` — 导入器：ID 重映射与引用来源定位
- `internal/preview` — 脱敏策略 HTML 预览页
