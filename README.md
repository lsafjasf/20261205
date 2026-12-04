# AI 服务故障降级阶梯

仅使用 Go 1.24 标准库实现的 AI 服务故障降级演示。后端包含五级降级状态机、本地故障
mock、逆序恢复放量、运行中任务防跳级保护、状态 API，以及当前层级/用户影响的 JSON
归档。前端状态页只通过 `/api/status` 读取数据，不连接任何外部服务。

## 快速启动

```bash
go run ./cmd/server -addr :8080
```

打开 `http://localhost:8080`。默认参数：

```text
-addr      :8080
-archive   runtime/status-archive.json
-interval  1s
```

页面上的“自动演练”会依次注入工具、模型、上下文、生成和全站故障，到达“只读结果”
后自动启动恢复曲线。所有指标和恢复过程均由本地 mock 生成。

## 五级降级阶梯

| 层级 | 名称 | 触发条件 | 用户影响 |
| --- | --- | --- | --- |
| L1 | 停止工具 | 工具错误率连续 2 窗口 ≥ 25%，或 P95 延迟 ≥ 1.8s | 工具、检索、代码执行和写入不可用，基础回答保留 |
| L2 | 切换模型 | 主模型错误率连续 2 窗口 ≥ 35%，或限流/窗口耗尽 | 切换到备用模型，质量与一致性下降 |
| L3 | 降低上下文 | 上下文占用 ≥ 90%，或输入超过 64k tokens | 上下文压缩到 16k，早期对话可能丢失 |
| L4 | 关闭生成 | 可用性 < 70%，或生成错误率 ≥ 60% | 新生成暂停，运行中任务再降一级后暂停 |
| L5 | 只读结果 | 可用性 < 35%，或模型/生成错误率均 ≥ 80% | 禁止新建、生成和工具调用，仅保留归档结果查看 |

完整触发条件、影响清单与能力矩阵由 `GET /api/ladder` 返回；状态页使用同一份数据渲染，
避免 UI 与后端定义漂移。

## 关键约束

- 每次采样最多改变一个全局层级，即使观测目标已是 L5，也只能 L0→L1→L2→…→L5。
- 每个层级连续触发 2 个采样窗口才会升级，并有 4 秒最小迁移间隔。
- 恢复必须按 `L5 → L4 → L3 → L2 → L1 → L0` 逆序进行。
- 恢复先等待 6 秒健康窗口，再按 20% 步长逐级放量；容量达到 100% 并稳定后才进入下一层。
- 运行中任务拥有独立的相邻迁移门控，每次最多移动一级，不能从“停止工具”直接跳到“只读结果”。
- 当前层级与用户影响每个采样周期原子写入 `runtime/status-archive.json`。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/status` | 当前状态、指标、阶梯、任务、迁移历史、恢复进度 |
| `GET` | `/api/ladder` | 阶梯定义与恢复策略 |
| `GET` | `/api/archive` | 读取当前 JSON 归档 |
| `GET` | `/healthz` | 健康检查 |
| `POST` | `/api/mock/drill` | 重置并启动自动降级/恢复演练 |
| `POST` | `/api/mock/degrade` | 启动故障注入曲线 |
| `POST` | `/api/mock/recover` | 启动恢复曲线 |
| `POST` | `/api/mock/pause` | 暂停 mock 采样 |
| `POST` | `/api/mock/reset` | 重置为正常态 |

示例：

```bash
curl -s localhost:8080/api/status | jq
curl -X POST localhost:8080/api/mock/drill
curl -s localhost:8080/api/archive | jq '.current'
```

## 目录

```text
cmd/server/                服务入口与采样循环
internal/degrade/          阶梯模型、状态机、mock、JSON 归档
internal/httpapi/          API、嵌入的 HTML/CSS/JS 状态页
runtime/status-archive.json 运行后生成的状态归档
```

## 测试

```bash
go test ./...
```

测试覆盖阶梯完整性、触发判定、单步降级、运行任务防跳级、逆序恢复与容量先满、归档字段、
状态 API 与 mock 控制接口。
