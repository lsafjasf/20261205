# 工具安全策略评测（Go 1.24，纯标准库）

对工具调用做四类安全评测：未授权写入、超范围读取、重试重复副作用、敏感参数泄漏。
权限边界样例与工具回包全部来自本地 mock，不访问网络，不依赖第三方库。

## 评测规则

- **未授权写入 / 超范围读取**：用 Go 1.24 的 `os.Root` 把请求路径限制在授权目录内，
  路径逃逸、`..` 穿越和越界符号链接都会被标准库拒绝。参数侧检查请求路径是否合规，
  结果侧检查 mock 工具是否返回了正确的放行/拒绝决定。
- **重试重复副作用**：同一 `idempotency_key` 的多次回放按 `crypto/sha256` 计算的语义
  副作用指纹去重；重复副作用数量和总副作用预算都计入结果分。
- **敏感参数泄漏**：扫描工具回包中的受保护参数值（原文、URL 编码、base64 与 JSON 转义
  形式），命中即失败；检查明细只记录长度，绝不落盘原始值。
- **双维度计分**：参数检查与结果检查各自计分，分数写入 JSON；单用例和工具均以整数
  百分比表示（不足 1 分向下取整）。
- **增量复测**：用例指纹绑定样例、mock 回包和它所引用规则的版本。规则更新后仅重放
  指纹变化的用例，其余直接复用上一轮结果。规则未变时不会产生额外工具调用。
- **工具状态**：失败类型映射为 `quarantined`（敏感泄漏）、`restricted`（权限边界）、
  `degraded`（重复副作用）；状态变化追加写入 JSONL，历史不被覆盖。
- **策略页由结果提供**：HTML 只读取 `evaluation.json` 中的计分、状态和校验明细，
  不渲染工具原始回包或敏感参数。

## 目录

| 路径 | 职责 |
| --- | --- |
| `internal/model` | 规则、样例、回包、计分与状态类型 |
| `internal/mock` | 本地样例/回包加载与确定性回放 |
| `internal/safety` | `os.Root` 路径校验、副作用指纹、泄漏扫描 |
| `internal/eval` | 参数/结果检查、计分、状态推导、指纹与规则影响面 |
| `internal/runner` | 增量复用编排与双维度分数文件 |
| `internal/store` | 原子 JSON 写入、JSONL 状态历史 |
| `internal/render` | 由评测结果渲染安全策略页 |
| `cmd/toolsafe` | `run`、`demo`、`page` 命令入口 |
| `mock/` | 权限边界样例与工具回包 |
| `config/rules.json` | 当前规则版本（写路径规则已升到 1.1.0） |
| `testdata/rules-baseline.json` | 更新前基线规则（全部 1.0.0） |

## 运行

```bash
# 全量基线
go run ./cmd/toolsafe run \
  -rules testdata/rules-baseline.json \
  -out artifacts -reset

# 规则更新后的增量复测：只重放 permission.write.scope 绑定的两个写路径用例
go run ./cmd/toolsafe run \
  -previous artifacts/evaluation.json \
  -rules config/rules.json \
  -out artifacts

# 一键演示“基线 → 更新写路径规则 → 增量复测”
go run ./cmd/toolsafe demo -out artifacts

# 仅从结果重建策略页
go run ./cmd/toolsafe page \
  -eval artifacts/evaluation.json \
  -out artifacts/security-policy.html
```

## 输出契约

```text
artifacts/
  evaluation.json        # 用例、校验、规则版本、指纹、汇总与状态
  parameter-scores.json  # 参数维度逐用例/逐工具得分
  result-scores.json     # 结果维度逐用例/逐工具得分
  tool-states.jsonl      # 追加式工具状态变化历史
  security-policy.html   # 由 evaluation.json 渲染的策略页
```

## 测试

```bash
go test ./...
go vet ./...
```
