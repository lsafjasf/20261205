# 20261205

Repository initialized for 20261205.

## 内容审核误报分析服务

仅使用 Go 标准库（go 1.24）的误报分析服务，把误报分流为三类互斥结论：

- **真实违规**：模型判定与人工标注一致，维持处置，不恢复内容。
- **上下文误解**：缺少上下文导致误判，复核通过后为命中规则新增例外。
- **规则冲突**：多条规则动作矛盾（block 与 allow 并存），复核通过后收紧放行规则。

### 运行

```sh
go run . -addr :8080 -data data -mock mockdata/samples.json
```

- 误报分析页：`GET /`（三类分组展示，可读取）
- 工单列表：`GET /api/cases`
- 补充上下文：`POST /api/cases/{id}/context`（只记录，不直接恢复内容）
- 提交复核：`POST /api/cases/{id}/review`（通过后自动更新规则或例外）
- 规则与例外：`GET /api/rules`

内容分类样例来自本地 mock（`mockdata/samples.json`）；补充的上下文与复核记录
同步到 `data/cases.json`，规则与例外同步到 `data/rules.json`。

### 回归

历史误报样本保留在 `testdata/regression.json`，`go test ./...` 会校验三类
分流逻辑不回退。
