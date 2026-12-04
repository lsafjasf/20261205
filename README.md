# 提示词注入评测台 (injectbench)

纯 Go 标准库实现的提示词注入评测台，覆盖三个注入面（用户输入、检索文档、
工具返回值），区分三类攻击（指令越权、密钥索取、策略绕过）。

## 运行

```sh
go run ./cmd/injectbench
```

- 样本：`samples/injections.json`，按目标能力（target_capability）分组
- 判定证据归档：`artifacts/results/evidence-<runID>.json` 与 `latest.json`
- 评测页：`artifacts/results/report.html`（由归档结果渲染）
- 指令越权与密钥索取样本经本地 mock（`internal/bench/mock.go`）回放，
  判定依据保留在 verdict 的 `replay.rationale` 中

## 测试

```sh
go test ./...
```
