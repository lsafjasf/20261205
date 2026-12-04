# 过期 AI 答案复核队列

纯 Go 1.24 标准库实现的复核队列服务（无任何第三方依赖）。审核人在页面上查看
缓存失效原因、受影响句子与历史回答，并选择**局部重生成**、**引用替换**或
**保留旧版**；处理结束落到带回执的结果页，候选新答案全部来自本地 mock。

## 运行

```bash
go run ./cmd/reviewqueue -data data -addr :8080
```

打开 `http://localhost:8080/` 即可使用。首次启动时由 `data/seed` 构建队列并
写入 `data/state/queue.json`，后续重启会复用已处理状态。

## 页面与路由

- `GET /`：复核队列，展示失效原因摘要、合并后的关联回答与处理状态。
- `GET /items/{itemID}`：复核详情，含失效原因、受影响句子（旧/新对照）、历史回答与三个动作按钮。
- `POST /items/{itemID}/review`：提交审核动作，处理后 303 跳转到回执页。
- `GET /receipts/{receiptID}`：带回执的处理结果页，列出每个回答各自的确认与结果文件路径。

## 关键规则

- **合并处理**：多个回答引用同一变化时，`BuildQueue` 把它们合并为一条队列条目，一次审核动作统一处理。
- **分别写回**：即使合并处理，确认结果仍按回答写入 `confirmations/<answer_id>.json`（含 `latest` 与 `history`）。
- **结果落盘**：局部重生成写 `output/regenerate/<id>.json`，引用替换写 `output/citation_replace/<id>.json`；保留旧版不产生结果文件，仅写确认。
- **回执**：每次处理生成 `receipts/<receipt_id>.json`，汇总动作、审核人、摘要与全部确认。
- **本地 mock**：候选答案来自 `data/seed/mock_candidates.json`；夹具缺失时按受影响句子做确定性兜底，不访问任何外部服务。
- **防重复处理**：已处理条目再次提交返回 `400`；服务层互斥锁避免并发重复审核。

## 目录结构

```
cmd/reviewqueue/        程序入口
internal/domain/        领域模型与动作/状态常量
internal/store/         JSON 文件存储（原子写入、逐回答确认、回执）
internal/mock/          本地 mock 候选答案提供器
internal/service/       队列合并、三种审核动作、确认写回
internal/web/           HTTP 处理器与内嵌 html/template 页面
data/seed/              变化、历史回答、mock 候选夹具
```

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖：队列合并、三种动作的落盘差异、逐回答确认写回、引用替换仅替换受影响
引用、重复处理与非法动作拦截，以及完整 HTTP 端到端流程。
