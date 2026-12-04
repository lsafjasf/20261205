# AI 用量预测页（Go 1.24 标准库）

按 **功能 × 模型 × 上下文长度** 三个维度，估计下一周期的 **Token 用量、
工具调用量与缓存成本**，给出 **预算区间** 与 **敏感度分析**。全部逻辑只用
Go 1.24 标准库，`go list -m all` 只有本模块，无第三方依赖。

> 预测结果仅用于预算规划与敏感度分析，**不能替代真实账单**；真实费用以
> 计费系统账单为准，页面与所有 API 均携带该声明。

## 需求与实现对应

| 需求 | 实现 |
| --- | --- |
| 按功能、模型、上下文长度估计下一周期 Token、工具调用、缓存成本 | 4 功能 × 3 模型 × 4 上下文档位 = 48 切片；`internal/forecast` 对每指标做周季节 + 最小二乘趋势 + 残差区间，汇总 30 天周期 |
| 给出预算区间与敏感度 | 每切片/总计输出 `low/base/high`；`config/budgets.json` 人工预算区间对比，状态 `within / at_risk / over`；mock 流量情景表 + Tornado 单因子敏感度 |
| Token、工具、缓存成本预测经 Go 1.24 标准库校验 | `go.mod` 声明 `go 1.24`、零依赖；`internal/verify` 复算成本恒等式/区间/汇总/预算/敏感度；`verify` 命令与 `go test ./...` 双重校验 |
| 人工价格调整与预算区间放进 JSON 文件 | `config/prices.json`（版本化价格本）、`config/budgets.json`（预算区间） |
| 实际数据回填后只更新偏差部分 | `backfill` 只追加 `data/deviations.json` 偏差并生成 `data/corrections.json` 因子；原预测快照不可变，下期才应用修正 |
| 人工调整价格或流量保留版本 | `data/price_versions.json` 与 `data/traffic_versions.json` 追加式版本日志；结果绑定 `price_version` / `traffic_version` |
| 预测不能替代真实账单，用量页由结果提供 | 页面由 `data/result.json` 经 `internal/report` 内嵌模板渲染；`/` 与 `/api/*` 全读结果；带免责声明 |
| 流量敏感度由本地 mock 给出 | `internal/mock` 确定性生成 84 天历史、上期实际值与由历史波动推导的敏感度情景，无网络 |

## 目录结构

```
config/prices.json        人工价格本（基线 pv-20261205-001）
config/budgets.json       人工预算区间（total/feature/model/slice）
internal/domain           领域类型与免责声明
internal/mock             确定性目录、历史、回填实际值、流量敏感度情景
internal/pricing          价格校验与三类互斥成本计算
internal/forecast         季节趋势模型、区间、流量版本解析、预算、敏感度
internal/reconcile        回填偏差-only 对账与修正因子
internal/store            原子 JSON 读写、版本日志、快照
internal/verify           标准库校验（成本复算与不变量）
internal/report           embed HTML 模板 + 内联 SVG + 视图模型
internal/api              页面与只读 JSON API
main.go, cli_*.go         CLI：run/mock/forecast/backfill/verify/price/traffic/budget/page/serve
data/                     运行时产物（gitignore，由命令生成）
```

## 快速开始

要求 Go 1.24+。

```bash
make test        # go test ./...（含 run 端到端测试）
make demo        # go run . run：生成完整 data/ 与 data/page.html
make serve       # go run . serve -addr :8080，打开 http://localhost:8080

go run . mock                 # data/history.json + data/actuals/2026-11.json
go run . forecast             # data/result.json + 快照 + data/page.html
go run . verify               # 复算并校验全部成本
go run . serve -addr :8080    # 页面与 API
```

`run` 一键演示完整闭环：重置 `data/` → mock 历史与上期实际值 → 播种价格
基线并追加 DeepSeek 降价版本 `pv-20261205-002` → 播种流量基线并追加
Agent +12% 调整 `tv-20261205-001` → 用 2026-11-04 前历史生成上期预测
`data/results/2026-11.forecast.json` → 回填得到 432 条偏差、48 个修正
切片 → 生成 2026-12 结果并渲染页面。

## 人工调整与版本

```bash
# 价格：复制 config/prices.json，修改 version 与价格后追加版本
cp config/prices.json /tmp/prices-new.json
go run . price adjust --file /tmp/prices-new.json \
  --operator zhangsan --reason "12 月商务协议调价"
go run . price history

# 流量：all | feature:<id> | model:<id> | slice:<功能|模型|上下文>
go run . traffic adjust --scope feature:agent --factor 1.12 \
  --operator product-owner --reason "Agent 上线导流"
go run . traffic list

go run . budget show   # 查看 config/budgets.json
```

同范围的多次流量调整按最新生效；`all/feature/model/slice` 不同范围的系数
组合相乘，结果中记录所有生效版本 ID。预算区间直接编辑
`config/budgets.json`，下次 `forecast` 生效。

## 实际数据回填（偏差-only）

回填文件格式同 `data/actuals/2026-11.json`（周期 ID + 每切片 Token 与
分种类工具调用合计）：

```bash
go run . backfill --file actuals.json \
  --forecast results/2026-11.forecast.json
```

命令只追加 `data/deviations.json` 批次（预测基准、实际、差值、偏差率、
修正因子），更新 `data/corrections.json`（每切片每指标乘法因子，带
0.25–4 安全钳制），**不修改**被对账预测。之后重新 `forecast`，新周期
仅在对应指标乘入偏差因子，页面「回填与偏差」展示 Top 偏差与批次摘要。

## 页面与 API

- `GET /`：由 `data/result.json` 实时渲染的预测页（KPI、预算对比、SVG
  成本构成/敏感度图、Tornado、三维汇总、48 切片可筛选明细表、回填偏差、
  价格/流量版本历史）。
- `GET /api/result` 完整结果；`GET /api/sensitivity` 敏感度；
  `GET /api/versions` 版本日志；`GET /api/deviations` 偏差与修正；
  `GET /health` 健康检查。

## 成本模型（三类互斥，不重复计费）

每切片周期量拆为未缓存输入、缓存写入、缓存读取、输出 Token，以及
`builtin/external/mcp` 三类工具调用：

- Token 成本 = 未缓存输入 × 输入单价 + 输出 × 输出单价
- 缓存成本 = 缓存写入 × 缓存写单价 + 缓存读取 × 缓存读单价
- 工具成本 = Σ 工具种类调用量 × 该种类单价

金额单位为人民币元；Token 单价为「元 / 百万 token」，工具为「元 / 次」。
预测区间由历史残差相对离散度推导并按周期天数聚合，取约 80% 中心区间。

## 测试与校验

```bash
go test -count=1 ./...
go run . verify
```

测试覆盖：mock 确定性与敏感度情景、价格校验与成本算术、预测不变量与
流量版本解析/组合、回填偏差与修正、原子存储与版本去重、页面渲染、
HTTP API、verify 篡改检测，以及根包 `run` 端到端编排和 CLI 调整命令。

## 备注

- `data/` 为运行时产物目录（已在 `.gitignore`）；`config/` 为随仓库
  提供的人工输入。演示数据全部来自进程内确定性 mock（种子 42），
  不访问网络。
- 本项目不包含真实账单接入；回填文件代表外部计费导出，接入真实系统时
  只需让计费导出符合 `domain.ActualsDoc` JSON 结构。
