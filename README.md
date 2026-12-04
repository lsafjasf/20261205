# 安全事件时间线（secfeed）

基于 **Go 1.24 标准库**（无第三方依赖）实现的安全事件时间线服务。提示词、检索、
工具、模型响应、人工处置五类事件按关联 ID 串成时间线；敏感字段经 HMAC 一致性
令牌脱敏后仍保持跨事件关系；异常关联来自本地 mock；撤销与补录只追加版本、
绝不覆盖已确认的攻击证据；补录版本与攻击证据持久化到 JSON 文件，事件页由
存储结果动态渲染。

## 需求对应关系

| 需求 | 实现位置 |
| --- | --- |
| 五类事件关联到同一时间线 | `internal/model`、`internal/pipeline` |
| 脱敏后保持事件关系（同值同令牌） | `internal/mask`（HMAC-SHA256 + 稳定盐） |
| 仅使用 Go 1.24 标准库处理 | 全模块，仅 `net/http`、`html/template`、`crypto/*`、`encoding/json` 等 |
| 异常关联来自本地 mock | `internal/anomaly`（`go:embed` 内嵌 JSON，载入时同规则脱敏后匹配） |
| 撤销/补录保留版本、不覆盖证据 | `internal/storage`（append-only 版本 + `ErrEvidenceImmutable`） |
| 补录不得覆盖原证据 | `pipeline.Backfill` 只新增事件并引用 `ref_event_id` |
| 版本与证据保存到 JSON | `data/events.json`、`data/versions.json`、`data/evidence.json` |
| 事件页由结果提供 | `internal/web` + `cmd/server`，HTML 由存储视图渲染，可导出快照 |

## 目录结构

```
cmd/seed/     生成演示数据（五类事件、证据确认、撤销、补录）
cmd/server/   HTTP 服务；-snapshot 可导出静态事件页
internal/
  model/      事件、版本、证据、mock 异常的数据结构
  mask/       HMAC 一致性脱敏（字段名 + 正文正则双通道）
  anomaly/    本地 mock 异常规则与令牌级关联
  storage/    JSON 原子写、版本留痕、证据不可变、SHA-256 校验
  pipeline/   入库/补录/撤销/确认/事件视图编排
  web/        net/http 路由与 html/template 页面
  app/        依赖装配
data/         运行期 JSON 数据与脱敏盐（git 忽略）
artifacts/    事件页快照等产物
```

## 快速开始

```bash
go test ./...                                  # 全部单元测试
go run ./cmd/seed -data data                   # 写入演示数据
go run ./cmd/server -data data -addr :8080     # 启动服务
# 导出静态事件页（数据仍完全来自 JSON 存储结果）
go run ./cmd/server -data data -snapshot INC-2026-0001 \
  -out artifacts/incident-snapshot.html
```

打开 `http://localhost:8080/` 查看关联索引，
`http://localhost:8080/incidents/INC-2026-0001` 查看事件页。

## HTTP API

| 方法与路径 | 说明 |
| --- | --- |
| `GET /` | 关联索引页（HTML） |
| `GET /incidents/{id}` | 事件页（HTML，结果含时间线、异常、证据、版本、JSON 原文） |
| `GET /api/incidents` | 全部关联 ID |
| `GET /api/incidents/{id}` | 事件页结构化结果（JSON） |
| `POST /api/events` | 事件入库（自动脱敏后写入） |
| `POST /api/backfill` | 补录事件（新增独立事件，原事件不变） |
| `POST /api/revoke` | 撤销事件（证据事件返回 `409`） |
| `POST /api/evidence` | 确认攻击证据（固化快照与 SHA-256 校验和） |
| `GET /api/mask-stats` | 脱敏命中数、令牌数与复用统计 |

## 关键设计

- **一致性脱敏**：盐值保存在 `data/mask.salt`（权限 0600）。同一原始值始终
  映射到同一 `TOK_*` 令牌，事件页“复用令牌”表格直接证明脱敏后关系未丢失；
  无盐值无法由令牌反推明文。
- **证据不可变**：事件一旦确认成证据，撤销/覆盖尝试返回
  `storage.ErrEvidenceImmutable`（HTTP 409），原 JSON 文件不变。
- **版本留痕**：创建、撤销、补录、确认证据均向 `versions.json` 追加记录，
  撤销记录携带撤销前快照。
- **防篡改**：证据含 SHA-256 校验和，加载时重算；被直接改文件后
  `verified=false`，事件页显示“已被篡改”。
- **原子持久化**：所有 JSON 写入采用临时文件 + rename，避免半写。
