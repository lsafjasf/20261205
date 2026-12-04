# 20261205

## 幻觉评测系统（Go 1.24，纯标准库）

对模型回答进行证据驱动的幻觉评测，四类问题独立判定，互不混用：

- `factual_error` 事实错误：原子断言与参考事实按结构化数值/单位或规范化文本核对，不做文本相似度打分。
- `citation_mismatch` 引用错配：核对引用摘录是否真实出现在来源原文中，以及来源能否支撑对应断言。
- `calculation_error` 计算错误：用内置算式解析器重算答案与参考表达式，比较结果与答案声称值。
- `uncovered_issue` 未覆盖问题：按问题定义的关键项（key terms）核对答案覆盖情况。

每条判定都带 `evidence` 证据数组，记录来源类型、定位符（如 `mock_answer.claims[...]`、
`reference_facts[...]`、`citations[...]`）和原文摘录；样本不足或证据链缺失时标记
`low_confidence` 并写入原因，而不是猜测结论。

### 本地 mock 模型

修复后的样本全部通过 `internal/mock` 的本地夹具返回，不调用任何真实模型或外部网络；
报告中的 `model.calls` 记录 mock 调用次数。

### 运行

```bash
# 运行评测，默认写入 artifacts/hallucination-evaluation.json
go run ./cmd/hallucination-eval eval

# 样本不足的低置信演示（只取前 2 个样本）
go run ./cmd/hallucination-eval eval -limit 2 \
  -out artifacts/hallucination-evaluation-low-confidence.json

# 启动评测页面与接口
go run ./cmd/hallucination-eval serve -addr :8080
```

HTTP 接口（标准库 `net/http`）：

- `GET /`：幻觉评测页面，展示分类汇总、结论、证据定位和低置信状态。
- `GET /api/report`：完整报告 JSON。
- `GET /api/judgments`：判定明细 JSON。
- `GET /healthz`：健康检查。

### 目录结构

- `internal/domain`：报告、样本、证据等领域类型。
- `internal/mock`：本地 mock 模型与 8 个固定样本。
- `internal/evaluator`：四类判定器、算式解析器、汇总与 JSON 持久化。
- `internal/server`：评测页面与 JSON 接口。
- `cmd/hallucination-eval`：`eval` / `serve` 命令行入口。

### 测试

```bash
go test ./...
go vet ./...
```
