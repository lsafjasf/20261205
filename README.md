# LeakGuard · 提示词泄漏检测与修复

纯 Go 1.24 标准库实现（无第三方依赖）的提示词泄漏检测后端，识别模型输出中的
系统指令、工具密钥与内部模板片段，并区分「合理解释」与「原文泄露」。

## 检测能力

- `system_instruction`：系统/开发者指令标记短语与 ChatML 等特殊 token。
- `tool_key`：OpenAI/AWS/GitHub/Slack/Google 密钥、Bearer、JWT、私钥块等正则规则，命中即脱敏。
- `template_fragment`：`{% %}`、`{{...}}` 占位符与内部模板水印。
- `verbatim_leak`：与受保护参考文本做词级最长公共子串（LCS），连续命中达到阈值即判原文泄露。
- `reasonable_explanation`：仅概念性讨论安全话题、无任何受保护材料时判为合理解释，不计泄漏。

合理解释与原文泄露样例均在 `internal/mock` 中本地模拟；检测与修复逻辑在后端完成。

## 修复流程

1. 检测确认泄漏后，先把**旧配置版本**与**原始触发输入**冻结为 JSON 文件快照。
2. 用**原始输入重放**模拟模型，得到不含受保护材料的安全回复。
3. 对重放输出复检，确认无泄漏。
4. 推进配置版本（提示词版本升级、工具密钥轮换），记录字段级**版本差异**。
5. 快照、检测报告、修复记录全部以 JSON 文件落盘。

## 目录

- `internal/leak`：类型、规则与检测器（含 LCS 逐字比对、脱敏、合理解释判定）。
- `internal/mock`：受保护参考文本、泄漏/合理样例与本地模拟模型重放。
- `internal/store`：JSON 文件存储、原子写、配置版本与快照。
- `internal/repair`：重放修复编排与版本差异。
- `internal/server`、`web/templates`：HTTP 接口与由检测结果渲染的泄漏页。
- `cmd/leakguard`：入口，`go:embed` 内嵌模板。

## 运行

```bash
go run ./cmd/leakguard -addr :8080 -data data
```

## 接口

- `GET /api/mock/samples` 本地 mock 样例
- `POST /api/detect/sample/{id}` 对单条样例检测
- `POST /api/detect` 自定义 `{"input","output"}` 检测
- `GET /api/reports`、`GET /api/reports/{id}` 报告列表/详情
- `GET /leaks`、`GET /leaks/{id}` 泄漏列表页与由结果提供的泄漏详情页
- `POST /api/repair/{reportID}` 重放原始输入并修复（写快照、记版本差异）
- `GET /api/snapshots` 旧配置与触发输入的 JSON 快照
- `GET /api/config` 当前配置（密钥脱敏）

## 测试

```bash
go test ./...
```
