# 工具调用计费服务

一个只使用 Go 1.24 标准库的计费服务：按调用结果和工具版本计价，区分内置、外部和重试补偿动作，价格规则绑定生效期，失败冲正与人工调整保留来源，账单可从 JSON API 和网页读取，状态持久化到 JSON 文件。

## 功能对应

- **三类工具动作**：`builtin`、`external`、`retry_compensation` 分别使用独立价格规则。
- **按结果计费**：每条规则为 `success`、`failure`、`timeout`、`rate_limited` 配置不同价格，不按请求次数统一收费。
- **本地 mock**：mock 响应决定工具版本和调用结果；既可在进程内调用，也可通过 `/mock/v1/invoke` 走 HTTP。
- **价格生效期**：规则使用半开区间 `[effective_from, effective_to)`；调用按 `called_at` 选择规则。新增未来规则不会提前生效，并会自动关闭旧规则的开放结束期。
- **失败冲正**：调用时先按成功价挂暂估费用；结果非成功时自动冲正暂估费用，再按实际结果价格挂最终费用。冲正记录包含原费用 ID、调用 ID、版本、结果和原因。
- **人工调整**：调整记录保留操作人、原因、关联单据和可选工具版本。
- **版本追溯**：账单行和逐笔账务均包含工具版本；账单可按 `tool_version`、`tool_kind`、`result` 和时间段筛选。
- **JSON 持久化**：价格规则的生效期、失败冲正、人工调整、调用和费用全部写入状态文件。
- **账单页**：`/bills` 直接读取并展示汇总、版本明细和账务来源；`/price-rules` 展示价格规则及生效期。

## 快速开始

```sh
go test ./...
go run ./cmd/billingd -addr :8080 -state data/billing_state.json
```

打开 <http://127.0.0.1:8080/bills?account_id=acct-demo>。账单页也支持按版本追溯：

```text
http://127.0.0.1:8080/bills?account_id=acct-demo&tool_kind=external&tool_version=2.1.0&result=failure
```

可选参数：

- `-addr`：监听地址，默认 `:8080`。
- `-state`：状态文件，默认 `data/billing_state.json`。
- `-mock-url`：让计费服务通过 HTTP 调用一个本地 mock 地址；不填则使用进程内 mock。服务自身始终暴露 `/mock/v1/invoke`。

## 计费模型

每个调用按以下步骤记账：

1. 在调用时刻按该工具版本的 `success` 价格挂一笔暂估费用（`phase=provisional`）。
2. 如果 mock 返回 `success`，暂估费用即最终费用。
3. 如果返回 `failure`、`timeout` 或 `rate_limited`，写入一条 `failure_reversal` 冲正暂估费用，再按实际结果价格写入最终费用（`phase=result`）。净额等于实际结果价格。

因此失败不会按请求次数计费，而会留下完整冲正痕迹。重试补偿动作使用自己的规则，例如 `retry_call@1.0.0` 超时价 `10` 分。

金额单位统一为分（`fen`）和人民币（`CNY`），JSON 字段为 `amount_fen`、`charged_fen`、`net_fen` 等。

## 常用调用

成功调用（mock 自动选择 `summarize@1.1.0`，2026 年价格 `90` 分）：

```sh
curl -sS -X POST http://127.0.0.1:8080/api/calls \
  -H 'Content-Type: application/json' \
  -d '{"account_id":"acct-demo","request_id":"demo-ok",
       "tool_kind":"builtin","tool_name":"summarize","scenario":"ok",
       "called_at":"2026-12-05T02:00:00Z"}'
```

失败的外部调用（`web_search@2.1.0` 成功价 `450` 分，暂估 `450`，冲正 `450`，最终失败价 `0`）：

```sh
curl -sS -X POST http://127.0.0.1:8080/api/calls \
  -H 'Content-Type: application/json' \
  -d '{"account_id":"acct-demo","request_id":"demo-fail",
       "tool_kind":"external","tool_name":"web_search","scenario":"fail",
       "called_at":"2026-12-05T02:05:00Z"}'
```

重试补偿调用（`retry_call@1.0.0` 超时价 `10` 分）：

```sh
curl -sS -X POST http://127.0.0.1:8080/api/calls \
  -H 'Content-Type: application/json' \
  -d '{"account_id":"acct-demo","request_id":"demo-comp",
       "tool_kind":"retry_compensation","tool_name":"retry_call","scenario":"timeout",
       "called_at":"2026-12-05T02:10:00Z"}'
```

人工调整（保留操作人、原因、单据和版本）：

```sh
curl -sS -X POST http://127.0.0.1:8080/api/adjustments \
  -H 'Content-Type: application/json' \
  -d '{"account_id":"acct-demo","amount_fen":-25,"reason":"service credit",
       "operator":"ops-alice","reference":"ticket-42","tool_version":"1.1.0",
       "occurred_at":"2026-12-05T02:15:00Z"}'
```

读取账单 JSON：

```sh
curl -sS 'http://127.0.0.1:8080/api/bills?account_id=acct-demo'
curl -sS 'http://127.0.0.1:8080/api/bills?account_id=acct-demo&tool_version=2.1.0'
```

## 价格变更

新增规则会按生效期启用。若旧规则是开放结束期，新增未来规则会自动把旧规则截止到新规则开始时刻；不会影响开始时刻之前的历史计价。

```sh
curl -sS -X POST http://127.0.0.1:8080/api/price-rules \
  -H 'Content-Type: application/json' \
  -d '{"tool_kind":"builtin","tool_name":"summarize","tool_version":"1.0.0",
       "currency":"CNY","effective_from":"2027-01-01T00:00:00Z",
       "result_prices_fen":{"success":100,"failure":0,"timeout":25,"rate_limited":0},
       "note":"summarize v1 2027 price change"}'
```

种子数据已包含 `summarize@1.1.0` 在 `2026-06-01` 至 `2027-01-01` 的 `90` 分价格，以及 `2027-01-01` 起的 `75` 分价格，可直接验证按期生效。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/api/calls` | 调用 mock 工具并记账；`request_id` 相同则幂等返回原记录 |
| `GET` | `/api/calls?account_id=&limit=` | 查询调用记录 |
| `POST` | `/api/adjustments` | 新增人工调整 |
| `GET` | `/api/price-rules` | 查询价格规则及生效期 |
| `POST` | `/api/price-rules` | 新增价格规则或未来变更 |
| `GET` | `/api/bills?...` | 读取 JSON 账单，支持 `account_id`、`from`、`to`、`tool_kind`、`tool_version`、`result` |
| `POST` | `/mock/v1/invoke` | 本地 mock 响应，返回 `tool_version` 和 `result` |
| `GET` | `/bills?...` | 可读账单页 |
| `GET` | `/price-rules` | 可读价格规则页 |

`/api/calls` 的 `tool_version` 是可选的 mock 版本提示；最终版本以 mock 响应为准。`scenario` 支持 `ok`、`fail`、`timeout`、`rate_limited`。

## JSON 状态文件

服务启动时若文件不存在会创建并写入种子价格规则。结构如下：

```json
{
  "schema_version": 1,
  "price_rules": [
    {
      "tool_kind": "builtin",
      "tool_name": "summarize",
      "tool_version": "1.1.0",
      "effective_from": "2026-06-01T00:00:00Z",
      "effective_to": "2027-01-01T00:00:00Z",
      "result_prices_fen": {"success": 90, "failure": 0, "timeout": 20}
    }
  ],
  "calls": [],
  "charges": [],
  "reversals": [
    {
      "amount_fen": 450,
      "original_charge_id": "chg_...",
      "source": {
        "type": "failure_reversal",
        "call_id": "call_...",
        "original_entry_id": "chg_...",
        "tool_version": "2.1.0",
        "result": "failure",
        "reason": "result=failure"
      }
    }
  ],
  "adjustments": [
    {
      "amount_fen": -25,
      "source": {
        "type": "manual_adjustment",
        "operator": "ops-alice",
        "reason": "service credit",
        "reference": "ticket-42"
      }
    }
  ]
}
```

写入使用临时文件加原子替换；业务更新失败时内存和磁盘都不会留下半成品。

## 本地 mock

内置 mock 工具：

| 类别 | 工具 | 版本 |
| --- | --- | --- |
| 内置 | `summarize` | `1.0.0`、`1.1.0` |
| 外部 | `web_search` | `2.0.0`、`2.1.0` |
| 外部 | `translate` | `1.2.0` |
| 重试补偿 | `retry_call` | `1.0.0` |

未指定版本时 mock 返回最新版本；未指定场景时默认 `ok`。mock 响应示例：

```sh
curl -sS -X POST http://127.0.0.1:8080/mock/v1/invoke \
  -H 'Content-Type: application/json' \
  -d '{"tool_kind":"external","tool_name":"web_search","scenario":"timeout"}'
```

## 测试

```sh
go test ./...
go test -race ./...
```

测试覆盖价格生效期、未来变更、结果计价、失败冲正持久化、幂等请求、人工调整来源、版本筛选、HTML 账单页和 HTTP API。
