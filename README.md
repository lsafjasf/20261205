# 模型评审规则编辑器

根据任务目标与正反样例生成分级评分标准的编辑器。后端与规则编排仅使用
Go 1.24 标准库；正反样例、规则版本与历史判定统一持久化在单个 JSON 文件中，
分级评分候选由本地 mock 生成（无任何外部模型调用）。

## 运行

```bash
go run ./cmd/revieweditor -addr :8080 -data data/review.json
# 浏览器打开 http://localhost:8080
```

首次启动会自动写入种子数据：1 个评审任务、4 个正反样例、1 个已发布的 v1
规则以及对应的 4 条历史判定。数据文件不存在时自动创建，写入采用临时文件 +
原子 rename，不会出现半写状态。

## 核心能力

- 分级候选：`internal/rubric/mock.go` 基于任务目标与样例，确定性生成 3 个
  维度、每维度 4 个等级；反样例锚定低分区，正样例锚定高分区，样例数超过
  等级槽位时通过 `unboundSamples` 显式报告。
- 规则检查：`internal/rubric/validate.go` 检查等级重叠（重复分值为阻断
  错误，相邻等级描述 Jaccard 相似度过高为提示）、证据不足（未绑定样例、
  失效样例、正反方向不匹配）与不可观察的主观描述（如“感觉/专业感”）。
  存在 error 时禁止发布，warning 可发布。
- 版本与历史：已发布规则不可修改，只能另存新版本；判定记录只追加，
  `internal/store` 不提供判定的更新/删除接口，历史判定永远不会被覆盖。
- 受影响重跑：发布新版本时按维度签名（权重、等级分值、描述、绑定证据）
  计算变更维度，只重跑命中变更维度的样本；未受影响样本沿用旧判定并标记
  `reused` 与 `sourceVersion`；任务目标变化则全部重跑。
- 可操作页面：`internal/server/static_assets` 为原生 HTML/CSS/JS，可编辑
  维度与等级、绑定/解绑样例、检查规则、保存草稿与发布，并展示每次发布的
  重跑/沿用清单与完整历史判定。

## 主要接口

- `POST /api/tasks/{taskID}/candidate` 生成本地 mock 分级候选
- `POST /api/tasks/{taskID}/rubrics` / `PUT /api/rubrics/{id}` 草稿
- `POST /api/rubrics/{id}/validate` 规则检查
- `POST /api/rubrics/{id}/publish` 发布并执行受影响重跑
- `GET /api/rubrics/{id}/judgments` 只读历史判定
- `GET/POST/PUT/DELETE /api/samples` 正反样例管理（被绑定的样例禁止删除）

## 测试

```bash
go test ./...
go test -race ./...
```
