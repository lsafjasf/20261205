# 20261205

Repository initialized for 20261205.

## 模型调用延迟 SLO 代理（Go 1.24，纯标准库）

按「功能类型 × 上下文规模」分桶管理模型调用延迟 SLO，超阈值时分别归因排队
（queue）、推理（inference）、流式传输（stream）三个阶段。功能类型与上下文规模
的阈值、P95 计算和滑动窗口均由 Go 1.24 标准库实现；三阶段延迟数据由本地 mock
生成器产生，不调用任何外部模型端点。

### 关键规则

- 分桶：`chat` / `summarize` / `code` × `small` / `medium` / `large` / `xlarge`，共 12 个桶。
- 样本保护：桶内活跃样本数低于 `protection.minSamples`（默认 30）时禁止自动降级，
  仅写入 `suppressed_insufficient_samples` 抑制记录。
- 自动降级：样本充足且 P95（nearest-rank）超过总阈值或任一阶段阈值时，记录
  `auto_degrade`；冷却期内重复超阈只记录 `cooldown_skip`。
- 样本窗口：按桶保留，同时受样本数上限（默认 60）和窗口时长（默认 120 秒）约束。
- 留档：样本窗口（含全部样本与三阶段观测 P95）和自动降级/抑制/冷却记录持久化到
  `artifacts/slo_archive.json`，原子写入。
- 保护阈值页：`GET /` 为只读 HTML 页面，另提供 `/api/thresholds`、`/api/protection`、
  `/api/windows`、`/api/records` 和 `/healthz`。

### 运行

```sh
make test          # 单元测试（含竞态检测可加 -race）
make demo          # 跑本地 mock 流程并写回 artifacts/slo_archive.json
make serve         # 启动保护阈值页，默认 :8080
go run . -demo-only -breach-bucket code/large -healthy-per-bucket 30 -breach-extra 8
go run . -addr :18237 -serve 5s   # 指定端口并 5 秒后自动退出
```

### 目录结构

- `internal/slo`：阈值类型、nearest-rank P95、滑动窗口、采集器、评估与降级决策。
- `internal/mocklatency`：排队/推理/流式三阶段本地 mock 延迟生成器（`math/rand/v2`）。
- `internal/archive`：SLO JSON 归档的加载与原子保存。
- `internal/httpui`：保护阈值只读页面与 JSON 接口。
- `internal/app`：组装 mock 流程、评估、留档与 HTTP 服务。
