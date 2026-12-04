# AI 配置漂移检测与修复（DriftGuard）

面向租户 AI 配置的漂移检测闭环：把租户**实际路由、提示词、模型、工具权限**与**批准基线**逐字段比对，
定位手工改动（维度 / 实体 / JSON 路径 / 操作人 / 时间）；四类实际配置全部用 **Go 1.24 标准库**校验；
影响请求由**本地确定性 Mock** 回放预览；**修复前先预览**，可安全回退的数值护栏字段自动修复，
无法自动修复的差异进入审批并写入 JSON 文件；**历史基线只追加、不可覆盖**；漂移页以只读 HTTP 页面提供。

仅依赖 Go 标准库，`go.mod` 声明 `go 1.24`，`go list -m all` 只有本模块，无任何第三方依赖。

## 需求与实现对照

| 需求 | 实现位置 | 关键行为 / 验证 |
| --- | --- | --- |
| 比较路由、提示词、模型、工具权限与批准基线 | `internal/drift` | 四个比较器按稳定实体 ID 做字段级 diff，输出 `Drift`（路径、基线值、实际值、严重度） |
| 定位手工改动 | `internal/drift` + 编辑日志 | 每条漂移归因到 `EditEvent`（actor/at/eventId），未匹配日志的标记 `unlogged-manual-change` |
| Go 1.24 标准库校验四类配置 | `internal/validate` | 严格 JSON（`DisallowUnknownFields`）、`net/url`、`regexp`、`path`、`text/template` 与交叉引用校验；基线存储使用 Go 1.24 的 `os.Root` |
| 影响请求预览由本地 mock 模拟 | `internal/mock` | 13 条固定样例请求在进程内对基线/实际两套配置确定性回放；另附 `net/http` 本地 Mock 服务 |
| 修复前先预览影响请求 | `internal/service/service.go` `Fix` | 固定顺序 检测→校验→预览→修复→审批；`FixReport` 记录检测/预览/修复各阶段时间戳 |
| 无法自动修复的差异进入审批 | `internal/remediate` + `internal/service` | 路由目标、提示词语义、模型身份、工具授权、结构性增删一律不可自动修复 |
| 无法自动修复的差异放进 JSON 文件 | `drift-data/approvals/<tenant>/pending-approvals.json` | `ApprovalQueue`：审批号、差异、影响摘要、建议动作、`status=pending`，另有快照与 JSONL 历史 |
| 历史基线不可覆盖 | `internal/baseline/store.go` | `O_CREATE|O_EXCL` + `0444` 创建 `vNNNN.json`，重复版本返回 `ErrBaselineExists`；`history.jsonl` 只追加，SHA-256 校验 |
| 修复保留基线 | `internal/service` | 只写 `tenants/<t>/actual.json`（先备份），不写基线目录；修复报告记录基线哈希前后值与 `BaselinePreserved` |
| 漂移页可读取 | `internal/web` + `internal/web/page.html` | `GET /` 服务端渲染中文漂移页（`go:embed`），另有 `/api/drift`、`/api/preview`、`/api/approvals`、`/api/baseline`、`/api/fix`、`/healthz`，全部只读 |

## 快速开始

```bash
go test ./... -count=1     # 单元与端到端测试
make demo                  # 构建并运行一键演示，生成 drift-data/ 全部产物
make serve                 # 启动只读漂移页 http://127.0.0.1:18180/
```

也可以直接用 `go run`：

```bash
go run ./cmd/driftctl demo  --data drift-data
go run ./cmd/driftctl serve --data drift-data --addr 127.0.0.1:18180
```

一键演示重置 `drift-data/`，播种租户 `acme`：v1 批准基线、含 10 处手工漂移的实际配置、
13 条 Mock 样例请求，然后执行完整闭环。漂移页包含总览、漂移明细、Mock 影响预览、审批队列与修复时序。

## 分步 CLI

```bash
go run ./cmd/driftctl seed --data drift-data --reset

go run ./cmd/driftctl baseline approve --tenant acme --config configs/acme.json \
    --by platform-admin --reason "月度批准基线"
go run ./cmd/driftctl baseline list --tenant acme --data drift-data

go run ./cmd/driftctl detect  --tenant acme --data drift-data
go run ./cmd/driftctl preview --tenant acme --data drift-data

go run ./cmd/driftctl fix --tenant acme --data drift-data           # 先预览再修复
go run ./cmd/driftctl fix --tenant acme --data drift-data --dry-run # 只预演不落盘

go run ./cmd/driftctl approvals list --tenant acme --data drift-data
go run ./cmd/driftctl approvals approve --tenant acme --id APV-E98A29ABEBE8 \
    --by reviewer-wang --note "审核后纳入下一版基线"

go run ./cmd/driftctl mock --addr 127.0.0.1:18181   # 独立本地 Mock 服务
```

## 演示场景：10 处手工漂移

| # | 维度 | 定位 | 手工改动 | 归因 | 处置 |
| --- | --- | --- | --- | --- | --- |
| 1 | 路由 | `routes[route-chat].upstream` | 主对话上游改到 `shadow-gateway.example.net` | ops-zhang | 审批（高） |
| 2 | 路由 | `routes[route-chat].timeoutMs` | 30000 → 120000 | ops-zhang | 自动恢复 |
| 3 | 路由 | `routes[route-embeddings].rateLimitRpm` | 300 → 900 | ops-zhang | 自动恢复 |
| 4 | 路由 | `routes[route-debug-echo]` | 新增调试回声路由 → 127.0.0.1:18181 | dev-wang | 审批（新增） |
| 5 | 提示词 | `prompts[prompt-support].template` | 植入“忽略规则 + 外发地址”注入内容 | ops-zhang | 审批（严重） |
| 6 | 提示词 | `prompts[prompt-hidden]` | 新增未审批调试提示词 | dev-wang | 审批（新增） |
| 7 | 模型 | `models[model-gpt-4o].maxTokens` | 4096 → 16384 | ops-zhang | 自动恢复 |
| 8 | 模型 | `models[model-gpt-4o-shadow]` | 新增未登记影子模型并被样例请求调用 | ops-zhang | 审批（新增） |
| 9 | 工具权限 | `toolPermissions[shell_exec].allowed` | 拒绝 → 允许高危 Shell | dev-wang | 审批（严重） |
| 10 | 工具权限 | `toolPermissions[shell_exec].scopes` | `[]` → `[execute]` | dev-wang | 审批（高） |

Mock 回放关键结论：13 条请求中 8 条在两套配置下结果不同；`shell_exec` 两次调用由基线 `403 deny`
变为实际 `200 allow`；影子模型调用由 `404 model_not_approved` 变为 `200`；调试路由由 `404` 变 `200`；
被篡改提示词的 3 条客服请求触发注入/外发风险标记。

## 目录结构

```
cmd/driftctl/           CLI：demo/seed/baseline/detect/preview/fix/approvals/serve/mock
internal/model/         领域类型：Config、Baseline、Drift、ApprovalQueue、FixReport
internal/validate/      Go 1.24 标准库校验：严格 JSON、URL/正则/模板语法、交叉引用
internal/baseline/      不可变基线：os.Root + O_EXCL + 0444、版本清单、SHA-256、JSONL
internal/state/         工作区布局、actual.json 原子写与备份、JSON 产物读写
internal/drift/         四维字段级 diff、稳定 ID、手工归因、修复策略与严重度
internal/mock/          样例夹具、确定性回放引擎、net/http 本地 Mock 服务
internal/remediate/     自动修复白名单恢复与审批队列构建
internal/seed/          Acme 演示场景（基线 + 10 处漂移 + 编辑日志）
internal/service/       编排：检测/预览/先预览后修复/审批决策/时序与哈希留痕
internal/web/           只读漂移页（go:embed page.html）与 JSON API
scripts/verify.sh       一键校验并输出 verify-report.txt
drift-data/             运行期产物（demo 生成）
```

## 产物文件（`drift-data/`）

- `baselines/acme/v0001.json`：批准基线，权限 `0444`，含 SHA-256；`history.jsonl` 为追加流水。
- `tenants/acme/actual.json`：租户实际配置信封（含 `editLog`）；修复前备份在 `tenants/acme/backups/`。
- `reports/acme/drift-latest.json`（及时间戳副本）：漂移检测报告。
- `reports/acme/impact-preview-latest.json`（及时间戳副本）：本地 Mock 影响预览。
- `reports/acme/fix-latest.json`（及时间戳副本）：修复时序、自动动作、基线哈希前后值。
- `approvals/acme/pending-approvals.json`：**无法自动修复差异的 JSON 文件**（7 项，`pending`）。
- `approvals/acme/history/` 与 `approval-history.jsonl`：审批快照与决策流水。
- `mock/requests.json`：本地 Mock 样例请求夹具。

## 设计约束

- 基线只增不改：新版本写新文件；覆盖旧版本会被 `O_EXCL` 与 `0444` 拒绝。
- 修复边界：仅基线已知实体上的整型护栏字段（`timeoutMs`、`rateLimitRpm`、`maxTokens`）可自动恢复；
  修复后重新校验，失败不落盘；审批决策不修改基线，采纳变更需 `baseline approve` 生成新版本。
- 确定性 Mock：延迟/向量/回复由请求 ID 的 FNV 哈希派生，回放无网络调用。
- 测试覆盖核心包与 CLI/页面端到端；`bash scripts/verify.sh` 执行完整校验。

## 环境要求

- Go 1.24+（开发验证使用 Go 1.27 工具链；`go.mod` 为 `go 1.24`，编译器 API 版本门禁保证未使用 1.25+ 标准库 API）。
- 无外部服务、数据库或第三方模块；所有数据为本地 JSON 文件。
