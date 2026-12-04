# AI 单位经济分析服务

按 **租户 / 功能 / 模型 / 缓存状态** 四个维度计算收入、Token 成本、工具成本、缓存成本与毛利。
仅依赖 Go 1.24 标准库；缺失成本由本地 mock 确定性生成；零成本必须有真实凭证；迟到成本
通过不可变 JSON 快照保留历史版本，结果可独立重算校验。

## 设计约束如何落地

- **纯标准库实现**：`go.mod` 声明 `go 1.24`，外部导入为零（`net/http`、`encoding/json`、
  `crypto/sha256`、`math/rand/v2` 等）。
- **金额用整数分**：所有金额以 `int64` 分存储与计算，定价用微-分/Token（1 分 = 1,000,000 微-分）
  做整数运算，避免浮点误差；有用量按向上取整至少 1 分。
- **缺失成本不按零计算**：缺失或为 `null` 的成本会进入 `GET /api/v1/missing`；存在缺失时
  聚合与快照直接失败（`ErrMissingCost`），由本地 mock 补齐并标记 `estimated=true`。
- **零成本必须有凭证**：入库时任何显式 0 金额都要求已登记的凭证 ID，否则返回 400；
  聚合引擎对快照数据做二次校验。
- **迟到成本保留原快照**：快照文件以 `O_EXCL` 方式创建（`snapshots/snapshot-v0001.json` …），
  永不覆盖；已生成快照后到达的成本被标记 `late` 并触发新版本，旧版本哈希不变。
- **可核验结果**：每个快照含规范化内容的 SHA-256、前一版本哈希（哈希链）、行级 `event_ids`
  溯源；`GET /api/v1/verify/{version}` 重算哈希、合计与毛利恒等式。

## 目录结构

```
cmd/unit-econ/          程序入口
internal/domain/        领域模型与维度定义
internal/mock/          本地定价表、确定性 mock 样例与缺失成本估算
internal/engine/        四维聚合、缺失成本拦截、零成本凭证校验
internal/store/         JSON 台账、凭证库、不可变快照与校验
internal/service/       编排：mock 补齐、迟到处理、快照生命周期
internal/api/           HTTP API 与内嵌单位经济页（go:embed）
data/                   运行期 JSON（events/costs/vouchers/manifest/snapshots）
```

## 运行

```bash
go run ./cmd/unit-econ -addr :8080 -data data
```

启动时自动播种 mock 台账（含两条故意缺失成本的事件）并生成 v1 快照。打开
`http://localhost:8080/` 查看单位经济页。

## 主要接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/results/latest` | 最新快照及校验状态 |
| GET | `/api/v1/snapshots` | 快照版本清单（哈希链） |
| GET | `/api/v1/snapshots/{version}` | 读取任一历史快照 |
| POST | `/api/v1/snapshots` | 手动生成新版本（有缺失成本时拒绝） |
| GET | `/api/v1/verify/{version}` | 重算哈希、合计与毛利校验 |
| GET | `/api/v1/missing` | 列出缺失/不完整成本，绝不按零处理 |
| POST | `/api/v1/missing/fill` | 本地 mock 确定性补齐缺失成本 |
| POST | `/api/v1/events` | 新增用量事件 |
| POST | `/api/v1/costs` | 录入真实成本（零成本需凭证，迟到自动出新版本） |
| POST | `/api/v1/vouchers` | 登记零成本真实凭证 |

## 测试

```bash
go test ./... -count=1
go vet ./...
```
