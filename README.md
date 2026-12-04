# 租户停用流程（Go 1.24 标准库）

面向“租户停用”的可恢复工作流：冻结租户 → 撤销模型权限 → 停用 API Key →
停止任务队列 → 分段导出数据 → 分段删除数据 → 安排数据清除 → 标记完成。
API Key 与模型权限样例来自进程内 / 独立进程的**本地 mock**（`net/http`）。
导出与删除按分段检查点落盘，可跨进程断点恢复；任何阶段失败都会阻止把租户
标记为完成，租户在完成前始终保持 `frozen`；分段任务与失败原因写入 JSON 文件；
历史审计只保留最小必要字段；状态页由 CLI 输出直接呈现。

## 环境要求

- Go 1.24+（`go.mod` 声明 `go 1.24`）
- 仅使用 Go 标准库，`go list -m all` 只有本模块，无第三方依赖

## 快速体验（一键演示）

```bash
go run ./cmd/tenant-deactivate demo
```

演示会自动：创建 `./state` 状态目录与 23 条本地样例数据；在随机端口启动本地
mock；第一次执行注入 `export` 第 3 段故障，展示失败阻断、冻结状态页与 JSON
失败记录；第二次执行从检查点恢复并跑完全部阶段，输出最终状态页与产物路径。

也可以先构建二进制：

```bash
go build -o bin/tenant-deactivate ./cmd/tenant-deactivate
./bin/tenant-deactivate demo
```

## 手动分步操作（双进程）

```bash
# 终端 1：启动本地 mock（默认 127.0.0.1:18080，被占用时用 --addr 换端口）
./bin/tenant-deactivate mock --addr 127.0.0.1:18080

# 终端 2：初始化租户与本地数据记录
./bin/tenant-deactivate init --tenant t-1001 --data-dir state \
    --records 23 --segment-size 5

# 执行 / 恢复停用流程（可重复执行，已完成阶段与分段自动跳过）
./bin/tenant-deactivate run --tenant t-1001 --data-dir state \
    --mock http://127.0.0.1:18080

# 输出终端状态页（加 --json 输出状态包 JSON）
./bin/tenant-deactivate status --tenant t-1001 --data-dir state

# 查看最小必要审计流水（--raw 输出 JSONL，--tail N 只看最后 N 条）
./bin/tenant-deactivate audit --tenant t-1001 --data-dir state

# 数据清除计划到期后执行（--force 忽略计划时间；默认计划延迟 720h）
./bin/tenant-deactivate purge --tenant t-1001 --data-dir state

# 清理某租户的全部状态与产物（需 --confirm）
./bin/tenant-deactivate reset --tenant t-1001 --data-dir state --confirm
```

通用 flag 也支持环境变量默认值：`TDA_DATA_DIR`、`TDA_TENANT`、`TDA_MOCK_URL`。

## 故障注入与分段恢复

`run` 的 `--fault` 可重复，语法 `target[:segment[:failTimes]]`：

```bash
# 导出分段 #2（下标从 0 开始）第 1 次尝试失败；首次 run 退出码为 1
./bin/tenant-deactivate run --tenant t-1001 --fault export:2:1

# 再次执行（不带 --fault）：已完成分段跳过，从 #2 继续直至完成
./bin/tenant-deactivate run --tenant t-1001

# 删除分段 #1 前 2 次尝试失败（验证多次失败后的恢复）
./bin/tenant-deactivate run --fault delete:1:2

# 阶段级故障：撤销模型权限第 1 次尝试失败
./bin/tenant-deactivate run --fault revoke_model_permissions:1
```

也可在 `<data-dir>/faults.json` 配置故障计划（CLI `--fault` 与文件计划合并）：

```json
{"faults": [{"target": "export", "segment": 2, "fail_times": 1}]}
```

故障语义按“尝试序号”生效：分段每次重试 `attempts` 加 1，当
`attempts <= fail_times` 时返回模拟失败；失败原因同时写入分段检查点与租户
记录。进程退出后重新 `run` 即从最后一个未完成分段恢复。

## JSON 状态文件

所有状态位于 `--data-dir`（默认 `./state`），写入采用“临时文件 + 原子改名”，
租户级 `flock` 防止并发停用：

| 路径 | 内容 |
| --- | --- |
| `tenants/<tenant>.json` | 租户总体状态（`active`/`frozen`/`deactivated`）、各阶段状态与摘要、失败历史、最后错误、mock 地址、冻结/完成时间 |
| `jobs/<tenant>-export.json` | 导出分段检查点：分段边界记录 ID、状态、尝试次数、SHA-256、产物路径、失败原因 |
| `jobs/<tenant>-delete.json` | 删除分段检查点，结构同上 |
| `audit/<tenant>.jsonl` | 追加式审计：`ts/tenant_id/action/stage/result/detail`，不含密钥、令牌与业务数据 |
| `purge/<tenant>.json` | 数据清除计划：编号、状态、计划执行时间、导出包清单、完成时间 |
| `store/<tenant>/records/*.json` | 本地样例数据记录（删除分段逐段移除） |
| `exports/<tenant>/segment-NNN.jsonl` | 分段导出产物（每行一条记录） |
| `deletions/<tenant>/segment-NNN.json` | 分段删除墓碑（被删记录 ID 清单与时间） |
| `locks/<tenant>.lock` | 租户排他锁 |
| `faults.json` | 可选故障注入计划 |

## 本地 Mock 端点

`mock` 子命令启动确定性种子数据（租户 `t-1001`：4 个 API Key、4 条模型
权限、3 个任务队列），完整路由：

- `GET /healthz`
- `GET /v1/tenants/{tid}/api-keys` / `POST /v1/api-keys/{id}/disable`
- `GET /v1/tenants/{tid}/model-permissions` / `POST /v1/model-permissions/{id}/revoke`
- `GET /v1/tenants/{tid}/queues` / `POST /v1/queues/{id}/stop`
- `GET /mock/state`、`POST /mock/reset`
- `POST /mock/control/fault`（`{"action":"disable_api_key","fail_times":1}`）、`GET /mock/control/faults`

Key 样例只返回掩码提示（如 `sk-demo-****a1b2`），不包含完整密钥。

## 测试与检查

```bash
go vet ./...
gofmt -l cmd internal
go test -count=1 ./...
go test -race -count=1 ./internal/mock/... ./internal/flow/... ./cmd/...
```

测试覆盖：分段多次故障后的跨实例恢复、校验和一致性、删除墓碑与幂等、
mock 500 阶段故障阻断完成与恢复、审计最小化、状态页内容、mock 端点与
故障控制、CLI `demo` 端到端与故障规格解析。

## 设计要点

- **冻结优先**：流程第一步把租户置为 `frozen` 并立即落盘；只有七个阶段全部
  成功才写入 `deactivated` 与 `completed_at`。
- **失败阻断**：任一阶段 / 分段出错即停止后续阶段，错误追加到租户与任务
  JSON，进程退出码为 1；重跑时仅执行未完成部分。
- **幂等恢复**：mock 处置接口本身幂等（已撤销 / 已停用 / 已停止直接返回），
  阶段与分段均以检查点状态为准，重复执行不产生重复副作用。
- **审计最小化**：审计只记录时间、租户、动作、结果与计数 / 错误摘要；
  密钥、Key 完整值与数据正文不进入审计。
- **状态页即输出**：`status` 与 `run` 结束时把 JSON 状态渲染为对齐的中文
  终端页面，不依赖任何 Web 服务或外部前端。
