# 内容安全策略模拟器

这是一个只用 Go 1.24 标准库实现的内容安全规则评估工具。它使用 9 条固定样本，
通过本地确定性 mock 得到分类与置信度，再分别应用旧版、新版策略，比较两者对样本
的阻断和分类结果。运行过程不会调用任何真实模型或外部服务。

## 功能

- 旧版 / 新版策略声明式规则，包含分类归一化、阻断阈值和高风险标记。
- 本地 mock 分类器，同一固定样本每次返回完全一致的结果。
- 差异分别输出为新增阻断、解除阻断、分类变化和高风险差异。
- 高风险差异必须逐条复核，服务端发布接口会拒绝未完成复核的发布。
- 每次模拟生成一个完整 JSON 快照，保存三组差异、阻断变化和高风险项。
- 提供 JSON API 和可直接访问的 HTML 差异页。

## 运行

```bash
go run .
```

默认监听 `http://localhost:8080`，快照保存到 `data/snapshots/`。可通过环境变量
调整：

```bash
ADDR=127.0.0.1:9000 SNAPSHOT_DIR=./tmp/snapshots go run .
```

打开首页后点击“运行新模拟”，会自动跳转到该次运行的差异页。

## 发布门禁

1. 运行模拟，生成快照并进入差异页。
2. 在“新增阻断”“解除阻断”“分类变化”区域分别查看结果。
3. 在高风险区域逐条点击“确认已查看”。
4. 所有高风险差异确认后，“发布新版策略”按钮才会启用。

即使绕过页面直接调用发布接口，只要仍有未复核的高风险差异，接口也会返回
`409 high_risk_review_required`。

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查，标明使用本地 mock |
| `GET` | `/api/samples` | 获取固定样本 |
| `GET` | `/api/policies` | 获取旧版和新版规则 |
| `POST` | `/api/simulations` | 运行模拟并保存快照 |
| `GET` | `/api/simulations` | 列出运行快照 |
| `GET` | `/api/simulations/{id}` | 获取完整快照 |
| `GET` | `/api/simulations/{id}/diff` | 获取分组差异 |
| `POST` | `/api/simulations/{id}/reviews` | 确认一条高风险差异 |
| `POST` | `/api/simulations/{id}/release` | 通过门禁后发布新版策略 |
| `GET` | `/simulations/{id}` | HTML 差异页，数据来自差异接口 |

复核请求：

```json
{
  "sampleId": "medical-claim",
  "reviewer": "safety-reviewer",
  "note": "已核对分类和阻断变化"
}
```

发布请求：

```json
{
  "releasedBy": "release-manager"
}
```

## 快照文件

快照写入 `SNAPSHOT_DIR/{runId}.json`，主要字段包括：

- `summary`：样本总数、三类变化数、高风险数和已复核数。
- `blockChanges.newlyBlocked`：新增阻断样本的完整新旧评估。
- `blockChanges.unblocked`：解除阻断样本的完整新旧评估。
- `classificationChanges`：分类标签变化样本。
- `highRiskItems`：全部高风险差异及其复核记录。
- `highRiskSampleIds`：高风险样本 ID，便于审计检索。
- `release`：`awaiting_review`、`ready` 或 `released` 状态及发布人、时间。

## 验证

```bash
go test ./...
go vet ./...
```

测试覆盖差异分组、JSON 快照、高风险复核门禁、发布接口和 HTML 差异页。
