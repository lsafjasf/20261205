# 20261205

Repository initialized for 20261205.

## 提示词场景矩阵编辑器 (Prompt Scenario Matrix Editor)

管理同一提示词模板在多组输入、语言和模型组合下的期望输出，运行前检查样本
覆盖与变量缺失，所有响应由本地 mock 供给。仅使用 Go 1.24 标准库实现，无任何
第三方依赖。

### 能力概览

- 同一模板 × 多输入组 × 多语言 × 多模型的笛卡尔组合，每个组合维护独立的期望
  输出、实际响应、状态、基准哈希与人工确认标记。
- 运行前检查：模板变量缺失（阻断）、未知变量（告警）、期望样本覆盖缺口
  （阻断）、基准失效组合（告警）。
- 本地 mock provider 依据组合键与渲染后的提示词确定性生成响应，支持
  `mock_overrides.json` 强制响应，全程无网络调用。
- 增量重跑：样本/模板更新后只重跑基准哈希变化的组合；人工确认结果默认不会被
  批量运行覆盖（单组合可显式强制重跑）。
- 可复现测试包：导出确定性 zip（`matrix.json`、`manifest.json`、可选
  `mock_overrides.json`、`README.txt`），离线 `verify-package` 重放并校验
  SHA-256 与每条期望，篡改即校验失败。
- 版本回退：每次结构/样本/运行变更生成不可变版本快照；回退前自动备份当前状态，
  回退本身也产生新版本。
- 人工确认与版本回退等所有关键操作写入 JSON 审计日志 `audit.json`。
- 场景矩阵通过 HTTP 接口（Go 1.24 方法路由）和内嵌单页应用展示。

### 数据文件（默认 `./data`）

- `matrix.json`：矩阵主文档（模板、输入、语言、模型、结果）。
- `audit.json`：追加式审计事件数组（人工确认、版本回退、运行、样本更新、导出）。
- `versions/vN.json`：不可变版本快照（含文档哈希与原因）。
- `mock_overrides.json`：可选的组合键 → 强制响应映射。
- `test-package-*.zip`：导出的可复现测试包。

### 快速开始

```sh
# 启动 Web/API 服务（首次启动自动写入演示矩阵）
go run ./cmd/matrix serve -addr :8080 -data ./data

# 命令行工作流
go run ./cmd/matrix check -data ./data
go run ./cmd/matrix run -data ./data                 # 运行全部组合
go run ./cmd/matrix rerun-affected -data ./data      # 仅重跑受影响组合
go run ./cmd/matrix run -data ./data -key casual|en|mini-a -force
go run ./cmd/matrix export -data ./data
go run ./cmd/matrix verify-package ./data/test-package-*.zip
go run ./cmd/matrix versions -data ./data
go run ./cmd/matrix rollback -data ./data -version 1
go run ./cmd/matrix audit -data ./data
```

### HTTP 接口

- `GET /api/matrix`、`GET /api/check`
- `PUT /api/matrix`（模板与维度）、`PUT /api/results/expected`（单个样本）
- `POST /api/results/confirm`（人工确认）
- `POST /api/run`、`POST /api/rerun-affected`
- `GET /api/versions`、`POST /api/rollback`
- `POST /api/export`、`GET /api/audit`

写接口通过 `X-Actor` 头标识操作者（默认 `anonymous`）。

### 代码结构

- `internal/matrix`：领域模型、确定性基准哈希、运行前检查。
- `internal/mock`：本地确定性 mock provider（`text/template` 渲染）。
- `internal/store`：原子 JSON 持久化、审计日志、版本快照。
- `internal/service`：运行/增量重跑、确认保护、回退、导出与离线校验。
- `internal/web`：HTTP 路由与内嵌场景矩阵页面（`static/`）。
- `cmd/matrix`：CLI 入口与子命令。

### 测试

```sh
go test ./...
```
