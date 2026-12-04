# 20261205

## 容量规划器（Go 1.24，仅标准库）

根据历史请求、上下文长度、并发峰值与模型配额预测未来资源。容量预测只用 Go
标准库实现（最小二乘趋势、季节指数、MAD 稳健异常检测），季节变化与异常流量
分别建模；人工锁定容量与普通预测分开维护，锁定不会被预测覆盖；容量不足时
给出分层降级方案，规划页完全由规划结果渲染，并支持保存容量快照。

### 目录结构

| 路径 | 职责 |
| --- | --- |
| `internal/domain` | 样本、配额、锁定、预测与规划结果的领域类型 |
| `internal/mock` | 本地确定性 mock：日内季节模式 + 标注异常尖峰（无网络） |
| `internal/forecast` | 季节分解、稳健异常检测、带区间的未来预测 |
| `internal/planner` | 需求换算、锁定优先、配额封顶、分层降级决策 |
| `internal/store` | `forecasts.json` 与 `locks.json` 独立持久化、快照 |
| `internal/report` | `embed` HTML 模板 + 内联 SVG 图表渲染规划页 |

### 命令

```bash
go build -o capacityplanner .

capacityplanner mock       # data/samples.json，本地 mock 历史样本
capacityplanner forecast   # data/forecasts.json，季节/异常分离的预测
capacityplanner lock \     # data/locks.json，人工锁定（独立文件）
  -start "2026-12-06 08:00" -end "2026-12-06 20:00" \
  -lock-rpm 1500 -lock-tpm 4000000 -lock-concur 22 -reason "大促保底"
capacityplanner unlock <id>
capacityplanner locks
capacityplanner plan       # data/plan.json + data/planning.html
capacityplanner snapshot   # data/snapshots/<时间戳>/ 保存当时全部状态
capacityplanner run        # 一键 mock -> forecast -> plan -> 页面
capacityplanner serve :8080  # 页面由规划结果实时渲染

# 通用参数：-dir -seed -buckets -horizon -period -rpm -tpm -concur
go test ./...              # 单元测试
```

### 关键设计

- **季节与异常分离**：先做 OLS 线性趋势 + 周期季节指数，再用稳健 z 分数
  （MAD × 1.4826，阈值 3.0）识别异常；异常桶不参与正常残差尺度计算，
  避免尖峰抬高基线。
- **锁定与预测分离**：锁定写入 `locks.json`，预测写入 `forecasts.json`。
  锁定期内有效容量取锁定值，预测值仅保留在 `recommended_*` 字段作参考；
  重新执行 `forecast` 不会改动锁文件。
- **保守规划口径**：需求采用预测上界 `Upper`（95% 区间，随步长放大），
  TPM 由请求上界 × 上下文上界换算，并发沿用 Little 律思路独立预测。
- **配额封顶**：有效容量超过模型硬配额时截断并标记 `capped_by_quota`。
- **分层降级**：L1 限速排队（≥80%）、L2 上下文压缩与小模型分流（≥95%）、
  L3 熔断保核心（≥110%），逐桶给出最高触发层级。
- **快照**：快照目录同时保存当时的预测、锁定与规划结果，便于回溯。
- **离线页面**：HTML/CSS/SVG 全部内嵌，无任何外部资源或第三方依赖。
