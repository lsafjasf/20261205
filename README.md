# ebudget · 错误预算消耗与可用性控制台

面向「错误预算消耗页」需求的 Go 服务：把**重试、超时、Schema 错误、用户取消**四类事件
分开统计并评估对可用性的影响；四类请求都在 **Go 1.24 标准库**中真实执行（`context`
超时/取消、指数退避重试、`encoding/json` Schema 校验、`net/http` 回环调用）；
模型侧使用**本地 Mock**，不访问任何真实模型；连续失败触发**降级兜底或暂停新请求**，
恢复前必须经过冷却与**稳定窗口**；**人工覆盖**可强制模式并记录**到期时间**，
到期时间持久化到 `override.json`。

零第三方依赖（`go.mod` 仅声明 `go 1.24`），前端为原生 HTML/CSS/JS（无构建步骤），
通过 `//go:embed` 编入二进制。

## 页面与契约

默认监听 `127.0.0.1:18091`（可用 `-port` 或环境变量 `PORT` 覆盖）：

- 错误预算消耗页：<http://127.0.0.1:18091/budget>
  - 四类分开的预算单位、终端失败、重试次数、可用性影响（pp）、预算占比与处置说明；
  - 滚动 10 分钟窗口、99% SLO、允许/已消耗/剩余预算、燃烧率与健康状态；
  - 场景按钮：正常、重试后恢复、重试耗尽、超时、Schema 错误、用户取消、全类型演练（14 步）。
- 可用性页：<http://127.0.0.1:18091/availability>
  - 断路器状态（闭合 / 降级 / 开路暂停 / 半开稳定窗口 / 人工覆盖态）；
  - 连续失败计数、降级/暂停阈值、冷却倒计时、稳定窗口进度；
  - 人工覆盖表单（模式 + 有效期 + 原因），到期时间写入 JSON；
  - 本地 Mock 故障注入（ok / timeout / schema / retry_flaky / retry_always / slow）、
    单次探针、连续失败演练（6 次）、恢复演练（驱动冷却 + 稳定窗口）、参数可调。

人工覆盖文件默认 `<工作目录>/override.json`，可用 `-override-file` 或 `OVERRIDE_FILE`
指定；本任务约定路径为 `/home/hj/userfeedback/uid4-0009/override.json`。

## 快速开始

```bash
go test ./...            # 单元 + HTTP 端到端测试（含 -race 可选）
go run .                 # 默认 127.0.0.1:18091，override.json 写在当前目录
# 或
make build && ./bin/ebudget
make test                # go test ./...
make test-race           # 竞态检测
```

启动后打开 `/budget` 点击「▶ 运行全类型演练（14 步）」，再到 `/availability`
点击「🚨 连续失败演练」与「✅ 恢复演练」即可看到完整熔断/稳定窗口/覆盖流程。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/healthz` | 健康检查（`go=1.24`、`stdlib_only=true`） |
| GET | `/api/budget` | 分类预算报告 + 本地规则建议 |
| GET | `/api/availability` | 熔断快照 + 预算摘要 + Mock 配置 + 覆盖文件状态 + 建议 |
| GET | `/api/overview` | 预算与可用性合并视图 |
| POST | `/api/invoke` | 执行单个场景 `{scenario}`（ok/retry_flaky/retry_exhaust/timeout/schema/cancel/probe） |
| POST | `/api/simulate` | 演练 `{preset: mixed\|outage\|recover, mode?, count?}` |
| POST | `/api/reset` | 清空台账、重置断路器与 Mock 配置（不动覆盖文件） |
| GET/POST | `/api/mock/config` | 读取/设置本地 Mock 模式与延迟 |
| GET/POST/DELETE | `/api/override` | 读取 / 设置（`{mode,ttl_seconds,reason,operator}`）/ 清除人工覆盖 |
| GET/POST | `/api/circuit/config` | 读取/更新阈值（降级 3 / 暂停 5 / 冷却 3s / 稳定窗口 4s / 稳定成功 2） |
| POST | `/api/circuit/reset` | 断路器重置为闭合（保留人工覆盖） |
| POST | `/mock/v1/infer` | 本地 Mock 模型推理端点（管线经回环 HTTP 调用） |

`override.json` 文档形状：

```json
{
  "mode": "degrade",
  "reason": "上游故障应急",
  "operator": "ui",
  "created_at": "2026-12-05T04:12:50.046834346+08:00",
  "expires_at": "2026-12-05T04:17:50.046834346+08:00",
  "expires_at_unix": 1796415170,
  "ttl_seconds": 300
}
```

## 设计要点

- **四类分开记账**：`internal/budget` 维护 10 分钟滑动窗口台账，按
  `retry/timeout/schema/cancel` 聚合终端失败、相关事件、重试次数与预算单位；
  每类给出 `impact_pp`（占总请求的可用性影响百分点）与预算占比，并生成中文影响评估。
  用户取消按 SLO 口径从分母剔除且不消耗错误预算。
- **标准库真实执行**：`internal/pipeline` 用 `net/http` 调用同进程托管的
  `internal/model` Mock；超时场景用 `context.WithTimeout(150ms)` 真实截断 700ms+ 慢响应；
  取消场景在 60ms 后 `cancel()`；重试场景按 40ms 起指数退避（40/80ms）并复用同一
  `request_id` 触发 Mock 的前两次 503；Schema 场景返回 `output` 为数字的坏契约，
  由 `encoding/json` 解码报错并归类，不做无效重试。
- **熔断与稳定窗口**：`internal/circuit` 状态机
  `closed → degraded（连续失败≥3，本地兜底）→ open（≥5，快速拒绝）→ half_open（冷却后探针）→ closed`；
  恢复要求稳定窗口时长内累计足够成功探针（默认 4s 且 ≥2 次）；半开探针失败立即重新开路。
  后台探针循环仅在 degraded/half_open 时发送真实探针，Mock 恢复后可自动闭合。
- **人工覆盖 + 到期持久化**：覆盖 `healthy/degrade/pause` 三态，设置即原子写入
  `override.json`（含 `expires_at` 与 `expires_at_unix`）；到期后 `Active()` 判定失效，
  自动回到熔断策略；页面每秒倒计时并展示到期时间。
- **本地规则建议**：`internal/advisor` 仅依据分类计数、燃烧率、熔断状态与 Mock 模式生成
  分级建议（critical/warning/info），不调用任何模型。

## 包结构

```
main.go                     入口：监听 127.0.0.1:18091、装配、信号优雅退出
internal/budget/            滑动窗口台账、分类聚合、预算/可用性计算、影响摘要
internal/circuit/           熔断状态机、稳定窗口、覆盖模型与 override.json 存储
internal/model/            本地 Mock 模型（故障注入、Schema 坏响应、降级兜底）
internal/pipeline/          场景执行：重试/超时/取消/Schema 的标准库管线
internal/advisor/           确定性规则建议
internal/web/               HTTP 路由、API、演练脚本、后台探针、嵌入页面与静态资源
```

## 验证

- `go build ./...`、`go vet ./...`、`gofmt -l .` 均通过；
- `go test ./...` 覆盖预算数学与窗口裁剪、熔断阈值/稳定窗口/覆盖到期/JSON 往返、
  四类管线真实行为、以及 HTTP 端到端（页面资源、14 步演练分类、覆盖文件生命周期、
   outage 轨迹与快速恢复、参数校验、重置）；`go test -race ./...` 通过。
