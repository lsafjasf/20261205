# 预付费额度预留与结算台账

本项目使用 **Go 1.24 + 仅标准库** 实现预付费信用额度的请求开始预留、四类结果结算、超时释放审计、本地 Mock 迟到账单、并发占用查询和按权限投递 JSON 文件。

## 需求映射

- 请求开始时调用 `POST /api/v1/reservations` 预留额度，预留记录包含账户、金额、幂等键、过期时间和占用来源。
- `success`、`failed`、`canceled`、`degraded` 分别通过 `POST /api/v1/reservations/{id}/settle` 结算，并写入各自的 JSON 数组文件。
- 所有额度变更在 `Ledger` 的同一把互斥锁内完成；可用额度恒为 `credit_limit - reserved - charged`，并发预留不会超额。
- 任务超时后由 `POST /api/v1/timeouts/release` 或后台扫描器释放，预留单保留为 `timeout_released`，并写入内存审计与 `audit.jsonl`。
- 本地 Mock 提供两条迟到账单样本；账单按 `id` 或 `idempotency_key` 去重，重复回放只返回原账单，不重复扣费。
- `GET /occupancy` 是内嵌中文占用页，页面仅通过 `GET /api/v1/occupancy` 读取汇总、来源分组和活动预留明细。
- 结算投递使用当前身份的结果级权限；`finance-admin` 可写全部文件，`settlement-operator` 只能直接写 `success.json` 和 `degraded.json`，`occupancy-viewer` 只读占用。

## 目录结构

```text
cmd/server/main.go              HTTP 服务、后台超时扫描、优雅关闭
cmd/demo/main.go                端到端演示：四类结算、并发、超时、Mock、权限
internal/ledger/types.go        领域类型、状态、权限常量和错误
internal/ledger/ledger.go       账户、幂等预留和锁内信用校验
internal/ledger/settlement.go   四类结算、重试、超时释放
internal/ledger/latebill.go     迟到账单追加、幂等和配额内扣费
internal/ledger/occupancy.go    并发占用与来源分组汇总
internal/ledger/delivery.go     权限路由和原子 JSON 数组文件写入
internal/ledger/principal.go    内置身份、Token 和权限集合
internal/ledger/mock.go         本地迟到账单样例与 Mock 场景
internal/ledger/http.go         路由、认证、JSON 响应和内嵌页面
internal/ledger/handlers.go     HTTP 处理器
internal/ledger/occupancy.html  并发占用页面
internal/ledger/*_test.go       领域、并发、权限和 HTTP 测试
```

金额统一使用最小货币单位“分”（`int64`），避免浮点误差；JSON 中 `1000` 表示 `¥10.00`。

## 快速开始

运行全部测试和竞态检测：

```bash
go test ./...
go test -race ./internal/ledger
go vet ./...
```

运行完整本地演示（产物写入 `.tmp/demo`，不会污染 `data/`）：

```bash
go run ./cmd/demo --dir .tmp/demo
```

启动 HTTP 服务：

```bash
go run ./cmd/server --addr 127.0.0.1:8080 --data-dir data/ledger
```

然后打开：

- 并发占用页：<http://127.0.0.1:8080/occupancy>
- 占用接口：<http://127.0.0.1:8080/api/v1/occupancy>
- 健康检查：<http://127.0.0.1:8080/healthz>

## HTTP 接口

所有接口使用 JSON。本地默认身份为 `finance-admin`；可通过 `X-Principal-ID` 或 `Authorization: Bearer <token>` 切换当前权限。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/healthz` | 健康检查 |
| `GET` | `/occupancy` | 内嵌并发占用页面 |
| `GET` | `/api/v1/occupancy?account_id=` | 读取占用汇总、来源分组和活动预留 |
| `POST` | `/api/v1/accounts` | 创建信用账户 |
| `GET` | `/api/v1/accounts/{id}` | 读取账户额度 |
| `POST` | `/api/v1/reservations` | 请求开始时预留额度 |
| `GET` | `/api/v1/reservations/{id}` | 读取预留单 |
| `POST` | `/api/v1/reservations/{id}/settle` | 按 `success/failed/canceled/degraded` 结算 |
| `POST` | `/api/v1/timeouts/release` | 立即扫描并释放过期预留 |
| `POST` | `/api/v1/late-bills` | 追加迟到账单（幂等） |
| `GET` | `/api/v1/late-bills?account_id=` | 读取迟到账单 |
| `POST` | `/api/v1/mock/late-bills` | 运行本地 Mock 迟到账单场景 |
| `GET` | `/api/v1/audit` | 读取审计事件 |
| `GET` | `/api/v1/settlements?outcome=` | 查询结算记录 |
| `GET` | `/api/v1/delivery/files?outcome=` | 读取 JSON 投递文件中的记录 |

### 预留与结算示例

```bash
curl -X POST http://127.0.0.1:8080/api/v1/accounts \
  -H 'Content-Type: application/json' \
  -d '{"id":"acct-demo","credit_limit":100000}'

curl -X POST http://127.0.0.1:8080/api/v1/reservations \
  -H 'Content-Type: application/json' \
  -d '{
    "account_id":"acct-demo",
    "amount":10000,
    "source":{"type":"http_request","id":"request-001"},
    "request_id":"request-001",
    "idempotency_key":"reserve-request-001",
    "ttl_seconds":300
  }'

curl -X POST http://127.0.0.1:8080/api/v1/reservations/RESERVATION_ID/settle \
  -H 'Content-Type: application/json' \
  -d '{
    "outcome":"success",
    "charge_amount":8600,
    "idempotency_key":"settle-request-001",
    "reason":"实际用量结算"
  }'
```

不传 `charge_amount` 时的本地结算策略为：成功按预留全额扣费；失败和取消为 `0`；降级按预留金额的一半结算。显式金额必须满足 `0 <= charge_amount <= reserved_amount`。

## 当前权限与 JSON 投递

内置身份：

| 身份 | Token / Header | 权限范围 |
| --- | --- | --- |
| `finance-admin` | `finance-token` 或 `X-Principal-ID: finance-admin` | 全部占用、审计、预留、结算和四类 JSON 文件投递 |
| `settlement-operator` | `operator-token` 或 `X-Principal-ID: settlement-operator` | 占用读取、预留、通用结算、迟到账单；仅可直接投递 `success.json`、`degraded.json` |
| `occupancy-viewer` | `viewer-token` 或 `X-Principal-ID: occupancy-viewer` | 仅占用读取 |
| `audit-auditor` | `auditor-token` 或 `X-Principal-ID: audit-auditor` | 占用和审计读取 |

服务启动后，结算记录按结果原子写入 `--data-dir` 下的 JSON 数组文件：

```text
data/ledger/settlements/success.json
data/ledger/settlements/failed.json
data/ledger/settlements/canceled.json
data/ledger/settlements/degraded.json
data/ledger/audit.jsonl
```

投递器按结算 ID 去重，因此同一结算因重试或权限切换再次投递时，不会在 JSON 数组中产生重复记录。身份缺少对应结果权限时，结算仍可按 API 操作权限完成，但响应的 `delivery.skipped` 会返回 `permission_denied`，且不会写入对应文件。

## 迟到账单 Mock

运行演示会执行以下本地 Mock：

1. 创建一个成功结算的原始请求；
2. 追加 `mock-bill-001`（`¥12.80`）和 `mock-bill-002`（`¥3.60`）两条迟到账单；
3. 使用同一幂等键回放第一条账单；
4. 断言回放结果为 `duplicate=true`，账户只扣一次费用。

也可以在服务运行时调用：

```bash
curl -X POST http://127.0.0.1:8080/api/v1/mock/late-bills \
  -H 'Authorization: Bearer finance-token'
```

迟到账单优先在当前可用额度内扣费；额度不足时账单仍会追加并标记为 `pending`，不会突破信用上限。重复 `id` 或 `idempotency_key` 的请求永远返回原账单。

## 并发与审计保证

- `Reserve` 在锁内重新读取账户并检查 `Available()`；50 个并发请求竞争 10 个单位额度时，测试断言恰好 10 笔成功、40 笔收到 `ErrCreditExhausted`。
- 每个预留记录 `Source.Type`、`Source.ID`、`RequestID` 和 `TaskID`；占用接口按来源聚合笔数与金额。
- 超时释放只把 `reserved` 状态转为 `timeout_released`，不删除预留单，并记录 `reservation.timeout_released` 审计事件。
- 审计同时保存在进程内存和 `audit.jsonl`，可通过 `GET /api/v1/audit` 读取。
- HTTP 层使用 Go 1.22+ 的方法路由模式，`go.mod` 声明 `go 1.24`，未引入第三方依赖。

## 验证结果

当前实现包含 11 个测试函数，覆盖并发超额、幂等预留、四类结算、超时审计、迟到账单重复扣费、权限文件路由、HTTP 页面/API、Mock 和超时接口；`go test ./...` 与 `go test -race ./internal/ledger` 均通过。

若环境安装的是更新版 Go，可使用 `GOTOOLCHAIN=go1.24.0 go test ./...` 强制以 Go 1.24 工具链验证。
