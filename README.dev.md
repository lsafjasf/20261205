# 交互式澄清向导（clarifywizard）

面向"需求含糊"场景的澄清向导服务。每轮只呈现少量高价值问题，展示问题为何
影响答案及影响范围；用户可跳过问题并保留未知状态，后续证据到达后可重新提问，
已回答问题不会被反复询问。跳过记录与后续证据都会写回 JSON 文件。

## 技术约束

- Go 1.24，仅使用标准库（`net/http`、`html/template`、`encoding/json`、
  `slices`、`embed`、`sync` 等），无第三方依赖。
- 未知状态、影响范围、分批提问、跳过重问与去重等全部规则在
  `internal/wizard` 中用标准库逻辑实现。
- 高价值问题（`high_value`）与追问候选（`follow_up`）均来自本地 mock
  （`MockSuggester`），无任何网络调用。
- 向导页由服务端 `html/template` 渲染（模板通过 `embed` 打包进二进制）。

## 目录结构

```
cmd/wizard/main.go            程序入口（flag 配置）
internal/wizard/model.go      会话/问题/证据/跳过记录领域模型
internal/wizard/mock.go       本地 mock 候选目录与关键词匹配
internal/wizard/engine.go     核心规则：分批、回答、跳过、证据重问
internal/store/store.go       JSON 文件持久化（互斥锁 + 原子重命名）
internal/server/server.go     HTTP 路由与表单处理
internal/server/templates/    html/template 向导页
data/session.json             运行时默认持久化文件
```

## 运行

```bash
go run ./cmd/wizard -addr :8080 -data data/session.json -batch 3
```

然后访问 http://localhost:8080/ 。首次访问会自动播种一个"登录功能"示例会话。

## 核心规则

- **少量高价值问题**：每轮最多 `-batch` 个（默认 3），按优先级降序取候选。
- **为什么影响答案 / 影响范围**：每个问题携带 `whyItMatters` 与
  `impactScope`，在页面上直接展示。
- **跳过保留未知**：跳过只把状态置为 `skipped`，问题仍是未知态，并追加一条
  含时间和原因的 `skipRecords` 审计记录。
- **证据到达后重问**：被跳过的问题仅在存在"晚于上次提问且未消费"的新证据时
  才重新进入批次；驱动重问后证据标记为 `consumed` 并记入问题的
  `evidenceRefs`，避免同一条证据反复触发提问。
- **不重复询问已回答内容**：`answered` 状态的问题永远不会再进入提问批次；
  mock 刷新候选时已存在问题的状态和答案也会被保留、去重。

## HTTP 接口

- `GET /` 渲染向导页（读取/播种会话，计算下一批问题）
- `POST /answer` 提交回答（字段 `question_id`、`answer`）
- `POST /skip` 跳过问题（字段 `question_id`、`reason` 可选）
- `POST /evidence` 追加后续证据（字段 `content`、`source` 可选）

所有写操作遵循 PRG 模式（303 重定向回 `/`），并立即把完整会话写回 JSON。

## 测试

```bash
go test ./...        # 引擎规则、JSON 持久化、HTTP 端到端
go test -race ./...  # 含竞态检测
```
