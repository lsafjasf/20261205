# 操作审计导出服务（audit-export）

基于 **Go 1.24 标准库**（`go.mod` 声明 `go 1.24`，`go list -m all` 只有本模块，
**零第三方依赖**）实现的操作审计导出服务：把**模型、检索、工具、权限**四类事件
按**调用链（TraceID）**汇总；敏感字段脱敏但保留**确定性哈希关联**；异常事件关联
样例取自**本地 mock**；导出快照后到达的新事件可生成**增量版本**；删除请求只能
移除**字段白名单**内的字段；审计页放在**按权限校验的回执路由**上；导出增量范围
与脱敏字段清单均在 **JSON 文件**中留存。

## 需求对照

| 任务要求 | 落地位置 | 验证方式 |
| --- | --- | --- |
| 按调用链汇总模型/检索/工具/权限事件 | `internal/chain/aggregate.go`，`ChainSummary.Kinds` 四类计数 + 事件时间线 | `go test ./internal/chain` |
| 敏感字段脱敏且保留哈希关联 | `internal/mask/`：HMAC-SHA256 确定性哈希，掩码 + `hash` 同存 | `go test ./internal/mask` |
| 四类事件放在 Go 1.24 标准库服务中 | `cmd/audit-export` + `internal/httpapi`，仅用 `net/http`/`html/template`/`encoding/json` | `go build ./...`、`go vet` |
| 异常事件关联样例取自本地 mock | `internal/mockdata/`（固定夹具 + `net/http` mock 服务 + HTTP 客户端） | `go test ./internal/httpapi` 中 `TestMockHTTPClientFetchesSamples` |
| 导出期间有新事件可生成增量版本 | `internal/export/exporter.go` 水标点快照 + `Hooks.AfterWatermark`；v2 范围 `(v1.through, wm]` | `TestIncrementalVersionCapturesEventsArrivingDuringExport` |
| 删除请求只能移除允许删除的字段 | `configs/deletion_policy.json` 白名单 + `internal/policy/deletion.go` + `internal/delete` | `TestDeletionAllowlistOverHTTP`、demo 拒绝单 |
| 审计页放在按权限的回执 | `GET /receipts/{exportID}` 与 `GET /audit`，RBAC 中间件（401/403） | `TestPermissionedAuditReceiptPage` |
| 记录导出增量范围、脱敏字段并在 JSON 留存 | 每版本 `exports/<id>/manifest.json` + `export_ledger.json` + `deletions.json` | `audit-export verify`、`internal/verify` |

## 一键体验（推荐）

```bash
make demo          # 等价于：go build -o bin/audit-export ./cmd/audit-export
                   #       ./bin/audit-export demo --data-dir artifacts/audit
```

演示会自动：重置 `artifacts/audit/` → 播种 17 条本地 mock 事件（4 条调用链）→
在随机端口启动本地 mock HTTP 服务并经 HTTP 拉取 3 条异常关联样例 →
生成 **v1 全量**（快照点 seq=17；钩子在快照后注入 `chain-req-1005` 4 条事件）→
生成 **v2 增量**（范围 `(17,21]`）→ 执行 3 个删除请求（1 单含非白名单字段被
整单拒绝、2 单白名单删除）→ 生成 **v3 全量**（seq≤24）→ 渲染审计回执 HTML 与
总览页 → 运行 `verify` 校验全部 JSON 产物（哈希、范围衔接、脱敏记录）。

关键结果（本次运行）：

- `export-v1` full `seq=(0,17]`：4 链 / 17 事件 / 52 处脱敏 / 17 个哈希关联组；
  同一 `api_key` 哈希 `sha256:baf78565e3f37453` 串联 chain-1001~1004 共 8 个事件。
- `export-v2` incremental `seq=(17,21]` base=v1：仅含新链 `chain-req-1005`；
  其中 `api_key`/用户邮箱/手机号哈希与 v1 **完全一致**（跨版本关联不断）。
- 删除：`chain-req-1002` 的 `payload.api_key`+`event_id` 请求返回 400 且零改动；
  `chain-req-1004` 删除 `payload.prompt`+`actor.email` 影响 4 事件；
  主体 `u-1001` 删除 `actor.phone` 跨 3 条链影响 13 事件。
- `verify` 全部 PASS：bundle SHA256、manifest 范围、增量衔接、脱敏字段留存。

也可以直接运行校验：

```bash
./bin/audit-export verify --data-dir artifacts/audit
```

## 目录结构

```
go.mod                         module audit-export（go 1.24，无 require）
Makefile                       fmt/vet/test/race/build/demo/verify/serve/mock
configs/
  masking_policy.json          敏感字段、脱敏策略、HMAC 盐环境变量名
  deletion_policy.json         可删除字段白名单 + 受保护字段
  rbac.json                    角色权限与演示令牌
cmd/audit-export/             CLI：serve / demo / mock / verify
internal/
  audit/                       领域类型：Event/Chain/Receipt/Manifest/Deletion…
  masked.go                    MaskedEvent/MaskedValue 等导出态具体类型
  mask/                        策略加载、递归脱敏、HMAC 关联哈希、报告聚合
  store/                       事件日志 JSON 持久化、水标点、字段级删除、删除台账
  chain/                       按 TraceID 聚合、异常信号检测、链内哈希关联
  mockdata/                    确定性夹具 + 异常样例 + mock HTTP 服务/客户端
  policy/                      RBAC 解析与删除白名单校验
  delete/                      删除编排（整单校验、台账、权限事件留痕）
  export/                      全量/增量版本、水标范围、bundle/manifest/receipt
  verify/                      产物自检（存在性、SHA256、范围衔接、脱敏记录）
  page/                        embed html/template 审计页（回执页 + 总览页）
  httpapi/                     net/http 路由、RBAC 中间件、JSON 与 HTML 处理器
  atomicx/                     临时文件 + rename 原子写 JSON
artifacts/audit/               `demo` 生成的 JSON/HTML 留存产物（已随本次运行生成）
docs/ARCHITECTURE.md           架构与关键设计说明
```

## 启动服务（双进程 / 单进程两种方式）

单进程（内置 mock HTTP，推荐手动体验）：

```bash
go run ./cmd/audit-export serve --addr 127.0.0.1:8080 \
  --data-dir ./audit-data --config-dir configs --with-mock
```

双进程（mock 独立进程，更贴近“样例取自本地 mock”）：

```bash
go run ./cmd/audit-export mock  --addr 127.0.0.1:18091
go run ./cmd/audit-export serve --addr 127.0.0.1:8080 \
  --data-dir ./audit-data --config-dir configs --mock-url http://127.0.0.1:18091
```

环境变量：`ADDR`、`DATA_DIR`、`MOCK_URL`、`AUDIT_MASK_SALT`（覆盖脱敏盐）。
首次启动且事件库为空时自动播种 17 条 mock 事件；数据落盘于 `<data-dir>/events.json`。

## 权限模型

| 角色 | 权限 | 演示凭据 |
| --- | --- | --- |
| `viewer` | `audit:view`（看审计页/链/回执/异常/台账） | 头 `X-Audit-Role: viewer` 或 `Bearer demo-token-viewer` |
| `auditor` | `audit:view` + `audit:ingest` + `audit:export` | `X-Audit-Role: auditor` / `demo-token-auditor` |
| `admin` | 上述 + `audit:delete` + `audit:config` | `X-Audit-Role: admin` / `demo-token-admin` |
| 匿名/未知角色 | 无 | 无凭据 → 401；角色无权 → 403（HTML 页返回 styled 401/403 页面） |

## HTTP 接口

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/healthz` | 公开 | 健康与当前水标 |
| GET | `/api/events?trace_id=&kind=&limit=` | view | 脱敏后的事件列表 |
| POST | `/api/events` | ingest | 写入单事件或 `{"events":[...]}` 批量，自动分配 seq |
| GET | `/api/chains` | view | 按调用链汇总（脱敏 + 异常信号 + 哈希关联） |
| GET | `/api/chains/{traceID}` | view | 单条调用链详情 |
| GET | `/api/anomalies` | view | 异常链 + 本地 mock 关联样例 |
| POST | `/api/exports` | export | 生成版本；body `{"mode":"full"}` 或 `{"mode":"incremental","base_export_id":"export-v1"}` |
| GET | `/api/exports` | view | 版本台账（含每个版本的增量范围） |
| GET | `/api/receipts/{exportID}` | view | 回执 JSON |
| GET | `/api/exports/{exportID}/bundle` | view | 脱敏聚合 bundle JSON |
| POST | `/api/deletions` | delete | 字段级删除请求（白名单强校验） |
| GET | `/api/deletions` | view | 删除台账（含被拒绝的请求） |
| GET | `/audit` | view | 审计总览 HTML 页 |
| GET | `/receipts/{exportID}` | view | **按权限的回执审计页**（范围、脱敏、链时间线、异常样例） |
| GET | `/` | 公开 | 落地导航页 |

## curl 走查

```bash
B=http://127.0.0.1:8080

# 1. 权限：匿名访问审计页 -> 401；viewer 看总览 -> 200
curl -s -o /dev/null -w '%{http_code}\n' $B/audit
curl -s -H 'X-Audit-Role: viewer' $B/audit | grep 操作审计总览

# 2. viewer 不能导出 -> 403；auditor 全量导出 -> 201 回执
curl -s -o /dev/null -w '%{http_code}\n' -X POST $B/api/exports \
  -H 'X-Audit-Role: viewer' -H 'Content-Type: application/json' -d '{"mode":"full"}'
curl -s -X POST $B/api/exports -H 'Authorization: Bearer demo-token-auditor' \
  -H 'Content-Type: application/json' -d '{"mode":"full"}'

# 3. 权限回执审计页（浏览器/curl 均可），viewer 可读
curl -s -H 'X-Audit-Role: viewer' $B/receipts/export-v1 | grep -E 'chain-req-1002|ANOM-001'

# 4. 新事件到达后生成增量版本
curl -s -X POST $B/api/events -H 'X-Audit-Role: auditor' -H 'Content-Type: application/json' \
  -d '{"event":{"event_id":"evt-new-1","trace_id":"chain-new","kind":"model","status":"ok","payload":{"prompt":"hi"}}}'
curl -s -X POST $B/api/exports -H 'X-Audit-Role: auditor' -H 'Content-Type: application/json' \
  -d '{"mode":"incremental","base_export_id":"export-v1"}'

# 5. 删除：非白名单字段整单拒绝（400，零改动）；白名单字段由 admin 执行（200）
curl -s -X POST $B/api/deletions -H 'X-Audit-Role: admin' -H 'Content-Type: application/json' \
  -d '{"target":{"type":"chain","id":"chain-req-1002"},"fields":["payload.prompt","payload.api_key"]}'
curl -s -X POST $B/api/deletions -H 'X-Audit-Role: admin' -H 'Content-Type: application/json' \
  -d '{"target":{"type":"chain","id":"chain-req-1004"},"fields":["payload.prompt","actor.email"]}'
```

## JSON 留存物（脱敏字段 + 增量范围）

`demo` 与 `serve` 共用同一套落盘格式（默认数据目录 `artifacts/audit/` 或 `./audit-data/`）：

```
<data-dir>/
  events.json                     # 事件日志（原子写；删除会真正移除白名单字段）
  deletions.json                 # 删除台账：applied/rejected、字段路径、影响事件数
  export_ledger.json             # 全部回执：版本号、模式、IncrementalRange、脱敏报告摘要
  demo-summary.json               # demo 运行汇总（仅 demo）
  verify-report.json              # verify 结果（仅 demo）
  audit-overview.html             # 当前状态审计总览页（仅 demo 落盘）
  exports/export-v<n>/
    receipt.json                  # 回执：版本、范围、申请人、文件路径、bundle SHA256、page_url
    manifest.json                 # ★ 增量范围 + 脱敏字段清单/统计/哈希关联组 + 文件哈希
    bundle.json                   # ★ 脱敏后按调用链汇总的导出内容（含异常样例）
    audit-page.html               # 该回执的审计页（仅 demo 落盘；服务端按需渲染同模板）
```

`manifest.json.incremental_range` 明确记录：`mode`、`base_version/base_export_id`、
左开右闭 seq 区间 `(after_seq, through_seq]`、起止时间、事件 ID 清单与计数。
`manifest.json.masking` 记录：策略文件、哈希算法、**盐值指纹**（不存盐本身）、
被脱敏字段名、每字段出现次数、以及 `hash -> 跨事件引用` 的关联组。

## 关键语义

- **水标与增量**：导出开始时在锁内快照 `Watermark{ThroughSeq}`；聚合只读取
  `seq ∈ (afterSeq, throughSeq]`。快照之后到达的事件 seq 更大，天然落入下一
  增量版本。`demo` 用 `Hooks.AfterWatermark` 确定性复现“导出期间新事件到达”；
  HTTP 服务则由并发写入 + seq 单调分配保证同一语义（见导出测试与 race 测试）。
- **脱敏与关联**：敏感字段（`api_key/token/secret/password/email/phone/prompt/
  user_input/query/client_ip`，可在 `configs/masking_policy.json` 调整）递归匹配
  嵌套载荷；原值替换为 `{masked, field, strategy, display, hash}`。哈希为
  `HMAC-SHA256(盐, 字段名 + NUL + 原值)` 的前缀，带字段名隔离；同一值跨事件、
  跨链、跨导出版本哈希稳定，因此脱敏后仍能做调用链关联。盐取 `AUDIT_MASK_SALT`
  环境变量，否则用策略文件内的演示盐；manifest 只留存盐指纹。
- **删除白名单**：删除请求的每个字段路径都必须命中 `deletion_policy.json` 的
  `allowed_fields`（`payload.prompt/user_input/query/client_ip`、`actor.email/phone`）。
  任一非白名单字段（如 `payload.api_key`、`event_id`）都会导致**整单拒绝**、
  事件零改动，并写入 `deletions.json` 与一条 `permission=denied` 审计事件。
  允许的字段从事件中真正删除（map key 删除 / actor 字段置空），后续全量导出不再
  包含；历史回执 bundle 是时点不可变快照，仍保留脱敏副本与哈希关联。
- **按权限的回执页**：`POST /api/exports` 返回的回执含 `page_url=/receipts/<id>`；
  该 HTML 审计页与 `/audit` 一样经过 `audit:view` 校验，匿名 401、越权 403。
  页面由 `html/template` + `embed` 渲染，展示范围表、脱敏清单与哈希关联、
  四条事件类型的链时间线、本地 mock 异常样例。

## 测试与校验

```bash
make test          # go test ./...（mask/store/chain/policy/export/httpapi 全覆盖）
make race         # go test -race ./internal/...
make vet          # go vet ./...
make demo         # 端到端生成产物并自检
make verify DATA=artifacts/audit
```

测试覆盖：哈希确定性/字段隔离/盐覆盖、脱敏递归与报告、seq 水标与半开区间、
删除路径与台账、调用链异常信号（chain-1002 四信号 + 跨三类事件 api_key 关联、
chain-1004 注入拦截）、导出 v1→v2 增量衔接与“快照后注入”、删除后 v3 字段消失而
v1 回执保留脱敏、HTTP 401/403/201/400 全链路、HTML 回执页权限与渲染、
mock HTTP 客户端拉取样例。

## 设计文档

架构分层、并发与持久化、增量协议、脱敏威胁模型与扩展点见 `docs/ARCHITECTURE.md`。

## 环境要求

- Go 1.24+（当前环境为 Go 1.27，`go.mod` 声明 `go 1.24`，无需工具链下载）
- 仅使用 Go 标准库；无需网络拉取依赖，`go build ./...` 离线可用。
