# 模型端点健康页（Go 1.24 标准库 + 本地 Mock + JSON 驱动恢复曲线/路由）

一个零第三方依赖的 Go 1.24 项目：持续评估模型端点的**成功率、首 Token 延迟（TTFT）、结构错误、限流（429）与恢复时间**；
限流与结构错误样例由内置本地 mock 按剧本产出；健康度恢复后按 `routing.json` 逐步放量；
健康页通过可核对的 JSON 查询返回全部数据，并绘制健康度恢复曲线。
恢复曲线与新请求路由均由 `data/recovery_curve.json`、`data/routing.json` 两个 JSON 文件维护。

## 需求对应

| 需求 | 实现 |
| --- | --- |
| 成功率 / TTFT / 恢复时间依托 Go 1.24 标准库 | `internal/probe` 仅用 `net/http`、`bufio`、`encoding/json`、`context`、`time` 真实探测 SSE 流；恢复时间由样本时间戳计算 |
| 限流、结构错误样例由本地 mock 给出 | `internal/mockup` 故障窗口循环产出 HTTP 429（`Retry-After`）、空 `choices` 的 200 JSON、破损 SSE 三类样例 |
| 持续评估 | `internal/monitor` 按周期探测，维护样本环、滑动窗口指标（成功率/分位 TTFT/分类计数）与健康状态机 |
| 健康恢复后逐步放量 | `internal/routing` 状态机：恢复确认 → 10% → 25% → 50% → 100%，健康恶化自动回退；每步写入 `routing.json` |
| 健康页在可核对的查询返回 | `/api/overview`、`/api/metrics`、`/api/samples`、`/api/audit` 等返回原始样本与聚合，页面所有数字来自这些查询 |
| 显示健康度恢复曲线 | 内嵌 `internal/web/index.html` 原生 Canvas 曲线：健康度面积线 + 成功率虚线 + 故障窗口带 + 恢复事件标记 + 悬停核对 |
| 恢复曲线由 JSON 文件维护 | 每个评估点原子追加到 `data/recovery_curve.json`（含恢复事件与恢复秒数），`/api/recovery-curve` 直接返回 |
| 新请求路由由 JSON 文件维护 | `data/routing.json` 定义端点、阶段与 `traffic_percent`；`POST /v1/chat/completions` 按比例确定性分流并记录决策 |

## 快速开始

环境要求：Go 1.24+（开发机为 Go 1.27，`go.mod` 声明 `go 1.24`，无任何外部依赖）。

```bash
# 默认：健康页 http://127.0.0.1:28080 ，本地 mock http://127.0.0.1:28081
go run ./cmd/healthpage

# 快速演示：约 10 秒走完 基线→故障→恢复→100% 放量（评估 100ms，剧本压缩）
go run ./cmd/healthpage --fast

# 或使用 Makefile
make test        # 全部单元 + 端到端测试（含 fast 完整周期）
make verify      # 构建二进制并用 scripts/verify.sh 做 curl/jq 全链路核对
make run         # 构建并以默认剧本运行（数据目录 ./data）
make fast        # 构建并以 --fast 运行（数据目录 ./data-fast）
```

启动后打开 <http://127.0.0.1:28080>。默认剧本时间线：0–4s 健康基线，4–18s 故障窗口
（探针交替收到 429 与结构错误），18s 起恢复；确认 2s 后按 10/25/50/100 各驻留 2s 放量，
约 25s 到达 100%。`--fast` 下全周期约 6–10s。

常用参数（也支持 `HEALTHPAGE_ADDR`、`HEALTHPAGE_MOCK_ADDR`、`HEALTHPAGE_DATA_DIR`、`HEALTHPAGE_TICK` 环境变量）：

- `--addr`：健康页监听地址，默认 `127.0.0.1:28080`（传 `127.0.0.1:0` 可随机端口）
- `--mock-addr`：本地 mock 监听地址，默认 `127.0.0.1:28081`
- `--data-dir`：JSON 状态目录，默认 `./data`
- `--tick`：探测间隔，默认 `1s`
- `--window`：默认指标窗口，默认 `30s`
- `--fast`：压缩剧本与放量时间

## 可核对查询 API

所有接口均返回 JSON，可直接在浏览器或 `curl` 中核对：

| 方法与路径 | 说明 |
| --- | --- |
| `GET /` | 健康页（内嵌单文件 HTML，含 Canvas 恢复曲线与路由面板） |
| `GET /api/healthz` | 进程存活检查 |
| `GET /api/overview` | 总览：状态/健康分、默认窗口与近 10 次指标、最近恢复事件、放量状态、文件路径 |
| `GET /api/metrics?window=30s` | 窗口聚合：样本数、成功/限流/结构错误计数与比率、TTFT avg/p50/p95/max、延迟 p95；`window` 支持 `10s`、`30s`、`1m`、纯秒数、`all` |
| `GET /api/samples?limit=50&kind=structural_error` | 原始探测样本（最新在前），可按 `kind=ok|rate_limited|structural_error|http_error|timeout|network_error` 与窗口过滤 |
| `GET /api/recovery-curve` | 直接返回 `recovery_curve.json` 文档（曲线点 + 恢复事件） |
| `GET /api/routing` | 直接返回并热重载 `routing.json`（外部编辑文件也会生效） |
| `POST /api/routing` | 手动设置 `{"traffic_percent":10}` 并原子写回 JSON（进入 manual 模式） |
| `POST /api/routing/resume-auto` | 恢复自动逐步放量 |
| `GET /api/routing/decisions?limit=20` | 最近新请求的路由决策（分桶、比例、选中端点、状态码、上游耗时） |
| `POST /api/evaluate` | 立即触发一次探测并返回原始样本与最新快照 |
| `GET /api/mock/state` | mock 当前阶段、剧本时长、请求计数 |
| `POST /api/mock/scenario` | 手动切换剧本：`{"phase":"outage"}` / `recovered` / `baseline` / `auto`（清除覆盖回到时间线） |
| `POST /v1/chat/completions` | 由 `routing.json` 驱动的新请求代理入口（支持 SSE 透传） |
| `GET /api/audit` | 交叉核对：样本总数、分类计数、曲线/路由文件状态、故障样例是否齐备 |

手动核对示例：

```bash
# 查看当前总览（成功率、TTFT、恢复时间、放量阶段）
curl -s http://127.0.0.1:28080/api/overview | jq '.status,.health,.snapshot.metrics'

# 核对结构错误与限流原始样本
curl -s 'http://127.0.0.1:28080/api/samples?kind=rate_limited&limit=20' | jq '.samples[] | {seq,kind,status_code,detail}'
curl -s 'http://127.0.0.1:28080/api/samples?kind=structural_error&limit=20' | jq '.samples[] | {seq,kind,detail}'

# 查看恢复曲线文件内容与恢复事件
curl -s http://127.0.0.1:28080/api/recovery-curve | jq '{points:(.points|length),events:.recovery_events}'

# 向路由入口发新请求（按 routing.json 的 traffic_percent 确定性分流）
curl -N -X POST http://127.0.0.1:28080/v1/chat/completions \
  -H 'Content-Type: application/json' -d '{"model":"mock-model","stream":true}'

# 强制 mock 立即进入故障/恢复，便于快速复现完整曲线
curl -s -X POST http://127.0.0.1:28080/api/mock/scenario -H 'Content-Type: application/json' -d '{"phase":"outage"}'
sleep 6
curl -s -X POST http://127.0.0.1:28080/api/mock/scenario -H 'Content-Type: application/json' -d '{"phase":"recovered"}'
```

分流确定性规则：请求带 `X-Request-Id` 时用 FNV-1a 哈希模 100 分桶；否则用进程内递增计数器
模 100。桶号 `< traffic_percent` 走候选端点，其余走稳定基线；因此连续 100 个无 ID 请求
在 `traffic_percent=10` 时恰好 10 个候选、90 个稳定（`scripts/verify.sh` 已断言）。

## JSON 文件契约

`data/recovery_curve.json`：

```json
{
  "endpoint": "mock-model-endpoint",
  "updated_at": "2026-12-05T00:00:00Z",
  "points": [
    { "seq": 12, "time": "...", "phase": "outage", "health": 0.075,
      "success_rate": 0.0, "ttft_p95_ms": 0, "window_rate_limited": 2,
      "window_structural": 2, "traffic_percent": 0, "recovery_seconds": 14.0 }
  ],
  "recovery_events": [
    { "id": "recovery-20", "started_at": "...", "recovered_at": "...",
      "recovery_seconds": 14.0, "failed_samples": 14,
      "first_failure_seq": 7, "first_success_seq": 20 }
  ]
}
```

`data/routing.json` 维护端点（候选/稳定）、匹配路由、放量阶段（百分比 + 驻留秒数）、
当前 `ramp` 状态机（`mode/phase/stage_index/traffic_percent/recovered_at/history`）。
控制器在恢复确认后逐阶段更新该文件；页面手动设置与外部编辑也通过同一文件生效
（服务每次路由/查询前按 mtime 热重载）。写入采用“临时文件 + 原子重命名”。

## 项目结构

```
cmd/healthpage/main.go        # 入口：flags/环境变量、信号优雅关闭
internal/app/app.go           # 装配：随机/固定端口、依赖、后台循环、生命周期
internal/probe/probe.go       # 标准库探针：HTTP/SSE、TTFT、结构校验、分类
internal/mockup/mock.go       # 本地 mock：时间线剧本、429/结构错误样例、健康 SSE
internal/monitor/monitor.go   # 评估循环、滑动窗口指标、健康状态机、恢复时间
internal/curve/curve.go       # recovery_curve.json 存储（原子写）
internal/routing/config.go    # routing.json 模型/存储/热重载/默认种子
internal/routing/controller.go # 恢复后逐步放量状态机（推进/回退/手动）
internal/routing/router.go    # 按 JSON 比例的确定性分流代理与决策环
internal/web/server.go        # HTTP API + 访问日志 + //go:embed 页面
internal/web/index.html       # 健康页：KPI、Canvas 恢复曲线、路由面板、样本表
data/*.json                   # 随仓库提供的 JSON 种子，运行时持续维护
scripts/verify.sh             # 构建 + fast 全链路 curl/jq 核对
```

## 测试与核对

- `go test ./...`：探针分类/超时、mock 剧本与故障样例、监控恢复判定与曲线落盘、
  路由持久化/精确分流/放量推进与回退、仓库 JSON 种子合法性、以及完整 fast 端到端周期
  （真实监听端口 + 临时数据目录，断言曲线形态、磁盘 JSON、代理分流与场景控制）。
- `go test -race ./internal/...`：竞态检测通过。
- `bash scripts/verify.sh`：构建真实二进制并断言全部关键行为（最近一次运行：
  恢复 2.28s、35 曲线点/1 事件、15 个故障凹陷点、100% 放量、100 请求精确 10/90 分流、
  审计到 12 条限流与 11 条结构错误样例）。

说明：本项目仅使用 Go 标准库，`go.mod` 声明 `go 1.24`，可在 Go 1.24+ 直接构建运行。
