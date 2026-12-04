# AI 安全策略变更影响评审（policyreview）

沿 **平台 → 租户 → 功能 → 运行中任务** 四级层级，评审 AI 安全策略变更的影响范围，
输出被 **新增、失效、冲突** 的规则，并以 JSON 文件与文本/HTML 评审页呈现结论。

仅依赖 **Go 1.24 标准库**（模块声明 `go 1.24`，无第三方依赖）。

## 能力概览

- 四级影响范围：对每个平台、租户、功能节点计算策略的新增、失效与效果变化。
- 规则三类结论：新增规则、失效规则（删除或停用）、冲突规则（同域冲突、跨层级覆盖冲突）。
- 就近生效：沿祖先链回溯，最窄层级的启用规则生效；同域出现 allow/deny 多规则判定为冲突。
- 运行中任务固定：运行中的任务保持启动时策略，本次变更不生效，重启后才采用新策略。
- 批准前模拟：`simulate` 只读取本地固定样本（文件或 `httptest` 本地 mock 响应），不改生效策略。
- 审计与回退：审计日志只追加；审计记录可硬删除，**回退不能恢复已删除的审计记录**。
- 评审页输出：文本评审页打印到标准输出，HTML 评审页与全部 JSON 写入输出目录。

## 目录结构

```
cmd/policyreview/        CLI 入口（simulate/approve/rollback/audit/audit-delete）
internal/domain/         层级、规则、任务、快照等领域类型
internal/hierarchy/      四级层级树与祖先链
internal/rules/          规则索引、就近生效、冲突检测
internal/diff/           新增/失效/冲突差异计算
internal/impact/         四级影响面与运行中任务策略固定
internal/mock/           本地固定样本：文件源与 httptest mock 服务
internal/audit/          只追加审计日志与删除/回退保护
internal/approval/       批准、状态持久化与回退
internal/review/         评审编排与 JSON 输出
internal/render/         文本评审页与 HTML 评审页
testdata/                固定样本（基线快照、拟议快照）
```

## 快速开始

```bash
# 使用本地固定样本模拟评审（默认读 testdata，输出到 out/）
go run ./cmd/policyreview simulate

# 通过本地 httptest mock 服务获取相同固定样本
go run ./cmd/policyreview simulate --mock-http --out out

# 批准拟议策略（留存上一版用于回退）
go run ./cmd/policyreview approve --out out

# 查看审计日志 / 硬删除一条审计记录
go run ./cmd/policyreview audit --out out
go run ./cmd/policyreview audit-delete --record audit-1 --out out

# 回退到上一版策略（不恢复已删除审计记录）
go run ./cmd/policyreview rollback --out out
```

可选参数：`--current`、`--proposed` 指定样本文件，`--out` 指定输出目录，`--actor` 指定操作人。

## 输出文件

模拟或评审后，输出目录包含：

- `rules_added.json`：新增规则
- `rules_invalidated.json`：失效规则（含删除/停用原因）
- `rules_conflicted.json`：冲突规则（标注同域/覆盖、既有/新增）
- `impact_assessment.json`：四级层级与运行中任务的影响范围
- `review_summary.json`：完整评审摘要
- `review_page.html`：HTML 评审页
- `audit.log.json`：只追加审计日志
- `policy_state.json`：当前生效策略与上一版本（回退依据）

## 需求对照

| 需求 | 实现位置 |
| --- | --- |
| 沿平台、租户、功能、运行中任务计算影响范围 | `internal/hierarchy`、`internal/impact` |
| 展示新增、失效、冲突规则 | `internal/diff`、`internal/render` |
| 平台/租户/运行中任务影响由 Go 1.24 标准库逻辑完成 | 全部 `internal/*`，仅用标准库 |
| 新增/失效/冲突规则写回 JSON 文件 | `internal/review.WriteOutputs` |
| 批准前可模拟固定样本 | `simulate` + `internal/mock`（只读、不改状态） |
| 运行中任务保持启动时策略 | `impact.evaluateTask`（`pinned` 语义） |
| 回退不能恢复已删除审计记录 | `internal/audit` + `approval.Store.Rollback` |
| 评审页由输出呈现 | 文本评审页（stdout）+ `review_page.html` |
| 固定样本模拟使用本地 mock 响应 | `internal/mock`（文件源与 `httptest` 服务） |

## 测试

```bash
go test ./...
go vet ./...
```
