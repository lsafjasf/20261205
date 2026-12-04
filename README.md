# LLM 评审校准器

用人工标注对照 LLM 评审结果，检测并校正位置偏差、长度偏差和同模型偏好。实现只使用
Go 1.24 标准库，候选评分与同模型偏好样例通过本地 mock HTTP 服务提供。

## 运行

```bash
go run . -rounds 3
```

默认行为：

- 读取 `data/calibration_pairs.json` 中的 24 组 pair（48 个正逆序 presentation）。
- 在 `127.0.0.1:24028` 启动本地 mock；端口占用时自动改用随机端口。
- 执行至少 3 轮校准，校准分达到 `0.90`、稳定度达到 `0.98` 才放行门禁。
- 写入 `data/order_samples.json`、`data/bias_records.json`、
  `data/calibration_result.json`、`data/calibration.html` 和
  `artifacts/calibration_report.json`。
- 门禁阻断时命令退出码为 `2`；可用 `-enforce=false` 只生成报告。

独立启动 mock，便于联调：

```bash
go run ./cmd/mockjudge -addr 127.0.0.1:24028
go run . -mock-url http://127.0.0.1:24028
```

## 门禁与数据

校准页由最终结果直接渲染。`order_samples.json` 保存正逆序样例及每个样例的原始结论、
校准结论和偏差信号；`bias_records.json` 保存三类偏差的指标、阈值、证据 pair 和校正策略。

```bash
go test ./...
```
