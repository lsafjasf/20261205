# 模型成本归因

把模型调用、重试、缓存和工具费用归因到功能、团队、客户，并在分析页解释跨期调整、预算差异和缺失成本。实现仅使用 Go 1.24 标准库，归档、审批和重算状态都落为 JSON 文件。

## 快速开始

```bash
# 一条命令：启动本地 mock → HTTP 拉取样例 → 生成 data/events.json → 启动分析页
go run ./cmd/attribution demo

# 打开 http://127.0.0.1:8080/
```

也可以分开运行 mock 与服务：

```bash
go run ./cmd/mock -addr 127.0.0.1:8091
go run ./cmd/attribution ingest -mock http://127.0.0.1:8091
go run ./cmd/attribution serve -addr 127.0.0.1:8080
```

其他命令：

```bash
go run ./cmd/attribution report -from 2026-01 -to 2026-02
go run ./cmd/attribution validate
go test ./...
```

`demo` 和 `serve` 也会在 `http://127.0.0.1:8080/mock/v1/calls`、`/mock/v1/tool-fees` 暴露同样的本地 mock 端点。

## 成本口径

| 分项 | 计算方式 |
| --- | --- |
| 调用 `call` | 非重试模型调用的 input/output token 费用 |
| 重试 `retry` | `retry_of` 非空的试次产生的 token 费用，与首次调用分开列示 |
| 缓存 `cache` | cache read/write token 按对应版本缓存单价计费，独立列示 |
| 工具 `tool` | 工具事件次数 × 有效价格版本中的单次调用价 |

总成本为上述分项之和，重试不会与调用重复计入。价格版本按事件时间戳解析；预算按周期中点解析，便于月度预算版本切换。

## 缺失成本不是零

- 模型调用缺少 `usage`、模型价格或工具价格时，对应分项保持 `known=false`，不会写入金额。
- 聚合结果同时给出 `known_events`、`missing_events`、`complete=false` 和 `missing_costs` 明细，页面会显示“缺失 n 条”。
- 找不到预算时，`budget.known=false`，`amount` 与 `variance` 都是 `null`，不按 0 预算处理。
- 支出中包含缺失成本时，预算差异也保持 `null`，避免把不完整支出与预算错误比较。
- `events.json` 缺失或为空时，API 返回 503，不会返回全零报告。

## 人工规则与审批

`data/rules.json` 归档全部规则版本，包括待审批、已过期和已归档版本。规则生效必须同时满足：

1. `approval.status=approved`，并有审批人和审批时间；
2. 事件时间落在 `effective_from`/`effective_to` 区间；
3. 审批时间不晚于报告截止时间 `as_of`；
4. 规则未归档。

多条规则命中时，优先更具体的匹配（事件 ID、功能、团队、客户、模型、工具），再按版本号和生效时间选择。分析结果保留规则 ID、版本、审批人和审批时间。

## 跨期调整

`data/adjustments.json` 中的每条调整包含转出周期、转入周期、归因维度、金额、原因、解释、审批和生效时间。已批准且已生效的调整会在转出周期记负、转入周期记正，并在两个周期的 `adjustments` 列表和总览中解释原因。待审批或未生效的调整不参与计算。

## 增量重算

`data/state.json` 保存每周期快照及输入指纹。每次分析：

1. 比较价格版本、预算、规则、调整和事件索引的旧/新输入，得到精确的受影响时间区间；
2. 对分析范围内每个周期计算输入指纹；
3. 指纹未变的周期直接复用快照，只重建受影响周期；
4. 响应中的 `recompute.affected_intervals`、`recomputed_periods`、`reused_periods` 可直接审计。

价格或预算只改二月时，一月快照会被复用；新增一月事件也只重算一月。指纹包含计算引擎版本，避免逻辑升级后误用旧结果。

## JSON 归档

| 文件 | 内容 |
| --- | --- |
| `data/events.json` | 本地 mock 拉取的调用与工具费用样例 |
| `data/prices.json` | 价格版本及生效区间 |
| `data/budgets.json` | 功能/团队/客户预算版本及审批 |
| `data/rules.json` | 人工归因规则全部版本、审批与生效时间 |
| `data/adjustments.json` | 跨期调整、原因解释、审批与生效时间 |
| `data/state.json` | 增量重算快照（本地生成，不提交） |

## HTTP API

| 路径 | 说明 |
| --- | --- |
| `GET /`、`/analysis` | 分析页 |
| `GET /api/analysis?from=2026-01&to=2026-02&as_of=2026-03-01` | 归因、预算、调整、缺失成本、重算信息 |
| `GET /api/rules` | 人工规则归档 |
| `GET /api/adjustments` | 跨期调整归档 |
| `GET /api/prices` | 价格版本 |
| `GET /api/budgets` | 预算版本 |
| `GET /api/health` | 健康检查 |
| `GET /mock/v1/calls` | 本地 mock 调用样例 |
| `GET /mock/v1/tool-fees` | 本地 mock 工具费用样例 |

## 目录

```text
cmd/attribution        CLI：demo / serve / ingest / report / validate
cmd/mock               独立本地 mock
internal/cost          单事件成本与分项
internal/pricing       价格版本解析与区间差异
internal/budget        预算解析与区间差异
internal/rules         人工规则审批、生效与匹配
internal/report        功能/团队/客户聚合、预算与调整
internal/recompute     周期快照、指纹与增量重算
internal/mockdata      调用/工具费用样例
internal/api           HTTP API 与分析页
web                    嵌入的分析页
```

样例中特意包含一个未知模型 `gamma-3` 和一个二月未定价工具 `browser_fetch`，用于展示缺失成本策略；它们不会被当作 0 计入总额。
