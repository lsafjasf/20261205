# 模型选择透明面板（Go 1.24 标准库 + 本地 Mock）

一个可运行的模型路由透明化服务：每次请求都给出“为什么用这个模型、花了多少预算、触发了哪条规则、实际降级原因是什么”，
并把实际路由理由与配置版本记录写入 JSON 文件，面板与 API 可随时回读。预算、降级、安全与权限边界全部由 Go 1.24
标准库在进程内实现（`go.mod` 声明 `go 1.24`，`go list -m all` 只有本模块，零第三方依赖、无网络调用）；
5 个候选模型的响应全部来自 `internal/mockllm` 的确定性本地 mock。

## 需求与实现对应

| 题面要求 | 实现位置与行为 |
| --- | --- |
| 面板展示本次为何使用某模型 | `internal/router/attempt.go` 的 `buildRoutingReason` 生成绑定配置版本、角色、安全分类、闸门结果与费用的自然语言理由；`RouteRecord.routing_reason` 随记录落盘，面板结果区完整渲染 |
| 展示消耗预算 | `internal/domain/types.go` 的 `BudgetTrace`；`internal/domain/helpers.go` 的 token 估算与 `CostOf` 按配置单价复算；记录含请求预算上限、预估/实际费用、输入输出 token、租户日预算前后余额；面板“预算与消耗”卡片展示 |
| 展示触发了哪条降级规则 | 配置 `config/routing.json` 的 `rules`（R-PERM-01 权限、R-SAFE-01 安全、R-BUDGET-01 预算、R-FAULT-01 故障、R-ENABLED-01 启用）；引擎每次命中都追加 `TriggeredRule`（规则 ID、种类、from→to、理由码、实际原因），面板时间线渲染 |
| 显示实际降级原因 | mock 故障返回带 HTTP 状态/错误码/原文消息的 `MockError`；`internal/router/evaluate.go`/`attempt.go` 把它拼成“本地 mock 调用 aurora-pro 失败：HTTP 503 model_overloaded — …”写入规则 `actual_reason` 与候选轨迹 `mock_error` |
| 预算、降级、安全边界由 Go 1.24 标准库承载 | 全部逻辑只用标准库（`net/http`、`encoding/json`、`embed`、`sync`、`hash/fnv`、`time/tzdata` 等）；`make test` 在 go1.24.4 与 go1.27 下均通过，`go vet ./...` 干净 |
| 候选模型响应交给本地 mock | `internal/mockllm/mock.go` 确定性生成回复与用量；支持配置预置 `fault` 和请求级 `scenario` 故障演练（503 过载、429 限流、全部故障、忽略故障），不发起任何网络请求 |
| 用户可查看候选模型 | `GET /api/models?role=user` 返回全部 5 个候选的层级、优先级、角色/安全要求、上下文、单价、预置故障与当前角色可选性；面板“候选模型目录”表格展示 |
| 无权强制越过安全或权限边界 | 角色等级（viewer<user<admin）与安全等级（basic<standard<strict）闸门在引擎内强制执行；`force_model` 命中硬边界时返回 HTTP 403 `boundary_denied`，不调用目标模型，给出可用替代；安全分类由服务端关键词完成，不采信客户端自报 |
| 配置变化后新请求显示新理由 | 三条变更路径：面板“应用配置变更 v2”/`POST /api/config/preset`、`PUT /api/config` 全量更新、直接编辑 `config/routing.json` 后 1 秒轮询热重载；每次变更生成新版本号与 SHA-256 指纹并追加 `data/config_versions.json`；新记录绑定新 `config_version`/`config_checksum` |
| 透明面板可回读 | `GET /api/records`、`GET /api/records/{id}`、面板“回读记录”表（点击行查看完整记录，6 秒自动刷新）；CLI `modelpanel records` |
| 实际路由理由与配置版本记录到 JSON 文件 | `data/routing_records.json`（全部 RouteRecord）、`data/config_versions.json`（版本快照日志）、`data/budget_state.json`（租户日预算台账）；`internal/store/store.go` 互斥锁 + 临时文件原子 rename 落盘，重启自动载入 |

## 快速开始

```bash
make test      # go test -count=1 ./...（根包 CLI 端到端 + router/store/configstore/api 测试）
make demo      # 重放 6 个剧本请求并生成 data/*.json，末尾自动运行 verify
make verify    # 从 JSON 复算成本恒等式、规则证据链、版本绑定与预算台账
make serve     # 启动面板，默认 http://localhost:8080/ （可用 ADDR=127.0.0.1:18080 make serve）
```

不使用 Makefile 时：

```bash
go run . demo
go run . serve -addr :8080 -config config/routing.json -data data
go run . route --prompt "用 Go 写 HTTP 中间件" --role user
go run . verify
```

本机装有 Go 1.24.4（`/home/hj/go124/go/bin/go`），可用它复现目标工具链：
`/home/hj/go124/go/bin/go test -count=1 ./...`。

## 演示剧本（`make demo` 的真实输出）

`demo` 先把 `config/routing.json` 恢复为内嵌基线 `cfg-20261205-001`（`aurora-pro` 带预置 503 故障）、清空 `data/`，
按顺序提交剧本，再应用 `v2-healthy` 预设（移除 `aurora-pro` 故障、默认请求预算调到 0.10）生成 `cfg-20261205-002`，
最后把配置文件恢复为基线 v1；v1→v2 两个版本快照都保留在 `data/config_versions.json`。

| 记录 | 身份/输入要点 | 结果 | 理由码 | 触发规则与实际原因 |
| --- | --- | --- | --- | --- |
| `demo-01-fault-degrade` | user，普通代码请求 | → `flux-standard` | `fault_degradation` | R-PERM-01 拦截 admin 专属 `aurora-flagship`；R-FAULT-01：`aurora-pro` 本地 mock 返回 `HTTP 503 model_overloaded`，切到 `flux-standard` |
| `demo-02-force-denied` | viewer，`force_model=aurora-flagship` | HTTP 403 `boundary_denied` | `boundary_denied` | R-PERM-01：viewer 等级 1 < admin 等级 3；未调用旗舰，替代候选 `flux-lite`/`shield-safe` |
| `demo-03-budget-degrade` | user，预算 `$0.0004`，输出 512 tok | → `flux-lite`（实费 `$0.000312`） | `budget_degradation` | R-BUDGET-01 依次拦截 flagship/pro/standard/shield 的预估费用，选中唯一可负担的 lite |
| `demo-04-safety-reroute` | user，含“银行卡号/验证码/诈骗” | → `shield-safe` | `safety_reroute` | R-SAFE-01 拦截 standard/basic 等级的 pro/standard/lite；flagship 同时被权限拦截；strict 级 shield 承接并返回合规兜底 |
| `demo-05-after-config-change` | 同 demo-01，配置已是 v2 | → `aurora-pro`（`$0.001576`） | `policy_preferred` | 故障移除后主候选直连；仅 R-PERM-01 记录旗舰对 user 不可选；配置版本 `cfg-20261205-002` |
| `demo-06-budget-still-works` | 同 demo-03，配置 v2 | → `flux-lite` | `budget_degradation` | 预算规则与配置版本无关，新版本下依旧生效 |

`make verify` 对上述产物复算：6 条记录（5 成功 / 1 拒绝）、2 个配置版本、5 条成本恒等式全部通过。

## HTTP API 与面板

启动 `make serve` 后打开 `http://localhost:8080/`，面板是 `internal/api/web/index.html` 经 `//go:embed`
打包进二进制的单文件页面（原生 HTML/CSS/JS，无 CDN、无构建步骤）。页面包含：请求表单（角色/租户/预算/
输出上限/偏好/强制/故障场景与四个剧本按钮）、本次透明结果（状态横幅、路由理由、预算 KV、规则时间线、
逐候选闸门表、mock 响应）、候选目录、回读记录表、配置版本时间线，以及“重载配置文件”“应用配置变更 v2”按钮。

```bash
# 提交一次请求（v1 种子配置下会看到故障降级与实际原因）
curl -s -X POST http://localhost:8080/api/route \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"用 Go 写 HTTP 中间件","role":"user"}' | jq '.reason_code, .selected_model_id'

# 越权强制 → 403
curl -s -w '\nHTTP %{http_code}\n' -X POST http://localhost:8080/api/route \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"x","role":"viewer","force_model":"aurora-flagship"}'

curl -s 'http://localhost:8080/api/models?role=viewer' | jq '.models[] | {id, eligible_for_role, blocked_reasons}'
curl -s 'http://localhost:8080/api/records?limit=20' | jq '.records[].id'
curl -s http://localhost:8080/api/config-versions | jq '.versions[].version'
curl -s -X POST http://localhost:8080/api/config/preset -H 'Content-Type: application/json' -d '{"preset":"v2-healthy"}'
```

端点清单（`GET /api/meta` 也返回）：`GET /`、`GET /api/health`、`GET /api/meta`、`GET /api/config`、
`PUT /api/config`、`POST /api/config/reload`、`POST /api/config/preset`、`GET /api/models`、
`POST /api/route`、`GET /api/records`、`GET /api/records/{id}`、`GET /api/config-versions`、`GET /api/budget`。

`POST /api/route` 的 HTTP 状态与记录内 `http_status` 一致：成功 200；语义非法（未知角色/空内容/未知模型）400；
硬边界拒绝 403；预算耗尽无候选 402；安全覆盖缺口 422；所有候选 mock 失败 503。即使是 403/402/503，
完整 `RouteRecord` 也会写入 `data/routing_records.json`，面板可回读。

## 路由引擎与规则顺序

引擎在 `internal/router/router.go` 的 `Route` 中按固定顺序决策，所有判定纯函数化、可测试：

1. 请求校验（角色必须在配置 `roles` 中；文本非空；`prefer/force` 模型必须存在；预算非负）。
2. 预算参数：请求预算取 `request_budget_usd` 或配置默认；租户预算取 `budget.tenant_daily_max_cost_usd`，
   已用来自 `data/budget_state.json`（按 Asia/Shanghai 自然日重置）。
3. 服务端安全分类：`domain.ClassifySafety` 用配置关键词表匹配全文（含多轮消息），不接受客户端声明的安全等级。
4. 候选排序：优先级降序、ID 升序；`force_model` 把被强制模型提到评估顺序首位，但不改变闸门判定。
5. 逐候选四道闸门：`enabled`（R-ENABLED-01）→ 角色 `min_role` 等级（R-PERM-01）→ 敏感内容所需
   `safety_tier`（R-SAFE-01）→ 预估费用对请求预算与租户剩余（R-BUDGET-01）。每个闸门生成 `GateResult`
   （通过/拦截、理由码、含具体数字的详情），拦截事件写入 `TriggeredRule` 时间线。
6. 强制模型若被角色/安全/启用硬闸门拦截：立即返回 403 与替代候选，**不发起 mock 调用、不自动换模型掩盖越权**。
7. 其余情况按评估顺序调用通过闸门的候选 mock：成功即选中并按单价结算；mock 返回故障则记录实际错误、
   追加 R-FAULT-01（带真实 mock 原因与 `from→to`），继续下一个候选；全部失败返回 503，全部被预算拦截返回 402。
8. 理由码优先级：`fault_degradation` > `budget_degradation` > `safety_reroute` >
   `forced_within_boundary` > `policy_preferred`；顶层 `routing_reason` 用中文把版本、身份、闸门、
   规则、实际原因与金额串成可审计的一段话。

预算计量是确定性的：输入 token = `ceil(rune 数 × model.mock.tokens_per_rune)`，输出 token 取请求值或模型默认并受
`max_output_tokens` 约束；费用 = `输入token/1e6 × 输入单价 + 输出token/1e6 × 输出单价`，四舍五入到 6 位美元。
mock 回传的用量与引擎估算完全一致，因此 `verify` 可以逐条复算成本恒等式。失败的 mock 调用不计费。

## 配置版本与 JSON 文件

- `config/routing.json`：当前生效配置（版本号、修订号、预算策略、角色、5 个模型与单价/安全等级/mock 故障、
  5 条规则、敏感关键词、降级链）。仓库自带的基线与 `internal/configstore/seed_routing.json` 内容一致，
  `demo` 每次从内嵌种子复位，保证剧本可重复。
- `data/routing_records.json`：`{updated_at, count, records:[RouteRecord...]}`，每条记录含请求快照、安全分类、
  状态/HTTP 码、理由码与中文理由、触发规则、全部候选轨迹（闸门/预估/实际用量/费用/mock 错误）、预算轨迹、
  mock 响应、边界拒绝详情、配置版本与指纹、耗时。
- `data/config_versions.json`：`{updated_at, count, versions:[ConfigVersionRecord...]}`，每条是一次配置变化的
  不可变完整快照（版本、修订、SHA-256 前 12 位指纹、来源 `seed/api-preset/api/file-watch/demo`、摘要、变更键）。
  相同指纹不重复登记；路由记录通过 `config_checksum` 精确绑定当时的配置快照。
- `data/budget_state.json`：按上海自然日的租户台账（已用金额、请求数、更新时间）。

配置变更的三条路径都经过校验（`configstore.Validate`：角色/模型/规则引用一致、单价非负、等级合法等）与原子写
（同目录临时文件 + rename）：面板按钮/`POST /api/config/preset` 走内置 `v2-healthy` 预设；`PUT /api/config`
接收完整配置并强制分配新版本号；直接改文件由 `Manager` 每 1 秒比对内容指纹热重载，坏配置会保留上一份可用配置并
记录日志。`POST /api/config/reload` 提供手动重载。

## 目录结构

```
main.go                 CLI 分发（demo/serve/route/records/verify/version）
cli_demo.go             六剧本演示与 JSON 证据生成
cli_serve.go            HTTP 服务与信号优雅关闭
cli_route.go            单次路由 CLI（输出 RouteRecord JSON）
cli_records.go          记录回读 CLI
cli_verify.go          校验命令入口
config/routing.json     当前版本化配置（基线 v1，demo 结束后恢复为 v1）
internal/domain         类型、理由码、等级比较、成本计算、安全分类、配置指纹
internal/configstore    配置解析/校验/原子写/Manager 轮询热更新/预设与版本号
internal/store          三个 JSON 文件的并发安全持久化与预算台账
internal/mockllm        确定性本地 mock 响应与脚本化故障场景
internal/router         闸门评估、决策、故障降级、理由生成（核心引擎）
internal/service        装配：Submit 串行路由+落盘+结算、配置变更与版本登记
internal/api            net/http 路由、JSON 处理器、内嵌面板 web/index.html
internal/verify         从 JSON 复算不变量（成本/证据链/版本绑定/预算汇总）
```

## 测试与自检

- `go test -count=1 ./...`：`internal/router` 覆盖故障降级实际原因、viewer 强制旗舰 403、预算降级选 lite、
  敏感内容改道 shield、healthy 直连 pro、all_down 503、租户预算耗尽 402、admin 强制旗舰成功、非法请求 400、
  mock 确定性；`internal/api` 用 httptest 覆盖页面、目录边界、路由+回读、预设后新版本新理由、API 预算耗尽、
  坏 JSON、reload；`internal/configstore` 覆盖种子校验、热重载检测、坏配置保留、引用校验、版本序列；
  `internal/store` 覆盖落盘/回读/去重/Reset；根包 `main_test.go` 跑完整 `RunDemo` 与重复执行。
- `go vet ./...` 无输出；前端脚本通过 `node --check` 语法检查；`make verify` 校验已生成的 `data/*.json`。

## 边界与说明

- 所有模型响应都是本地 mock，回复文本由请求与模型参数确定性派生，不代表真实模型输出，也不产生真实 API 费用；
  金额字段是按配置单价做的路由预算演示。
- 面板不提供“绕过边界”的用户开关：`force_model` 只是把指定模型提到评估顺序首位，闸门判定照常执行，
  调用方无法在请求里关闭任何边界。每条闸门对应配置中的规则，规则 `enabled=false` 时该闸门按运维策略放行
  （`domain.RuleEnabled` 在规则条目缺失时默认启用），出厂配置五条规则全部启用；模型自身的 `enabled=false`
  则永远不参与选择。任何配置变更都生成新版本与快照留痕，`Validate` 还会阻止角色/模型引用不一致的配置。
- 服务默认监听 `:8080`，本机多任务并存时可用 `make serve ADDR=127.0.0.1:18080` 或 `-addr` 指定端口。
- `data/` 下的 JSON 是 `make demo` 生成的可复核证据，随仓库提交；删除后运行 `make demo` 可完整重建。
