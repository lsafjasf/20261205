# 人工复核分层采样（review-sampler）

面向模型评测的人工复核采样工具，仅依赖 Go 1.24 标准库。

## 能力

- **三维分层抽样**：按 `失败类型 × 模型版本 × 风险等级` 分层，候选来自本地
  `data/mock/candidates.json`；每个非空层至少抽 1 个，失败案例必被覆盖，
  同时保留成功案例层，不会只抽成功案例。
- **重复样本合并**：抽样前按内容指纹（SHA-256）去重，保留首条样本，
  其余 ID 记录到 `merged_ids`，评测集回写时同样按指纹幂等合并。
- **采样比例与覆盖缺口**：报告记录目标比例、整体/失败/成功三类实际比例、
  逐层比例，并输出两类缺口：
  - `missing_stratum`：基于候选中观测到的组合证据推导，期望分层但无候选；
  - `partial_coverage`：层内有样本未抽中。
- **复核结论回写**：决定从本地 `data/mock/decisions.json` 读取，结论回写
  样本库；被否决样本回写评测集，重复执行不产生重复条目。
- **覆盖页可读**：`data/coverage.html` 供人工查看，内嵌 JSON 数据岛，
  `coverage` 子命令直接从 HTML 读回报告并打印缺口。
- **JSON 持久化**：采样比例、回写结论与全部状态均保存在 `data/` 下的
  JSON 文件中，写入采用临时文件 + 原子 rename。

## 目录

```
cmd/review-sampler/      CLI 入口（sample / review / coverage）
internal/model/          领域模型与报告结构
internal/store/          JSON 文件读写（原子写）
internal/sampler/        指纹去重、分层抽样、缺口计算
internal/review/         复核决定应用与评测集回写
internal/coverage/       HTML 覆盖页渲染与读回
data/mock/               本地 mock 候选样本与复核决定
data/*.json              运行后生成的样本库、评测集、采样报告
data/coverage.html       运行后生成的覆盖页
```

## 使用

```bash
# 1. 分层抽样（ratio 为目标采样比例，seed 保证结果可复现）
go run ./cmd/review-sampler sample -data . -ratio 0.3 -seed 42

# 2. 应用 data/mock/decisions.json 中的人工复核结论
go run ./cmd/review-sampler review -data .

# 3. 从覆盖页 HTML 读回采样比例与覆盖缺口
go run ./cmd/review-sampler coverage -data .

# 运行测试
go test ./...
```

## 抽样规则

- 层内配额 `quota = max(1, round(层内总数 × 目标比例))`，且不超过层内总数；
  因此非空失败层至少有 1 个样本进入复核。
- 层内使用 `math/rand` 带种子洗牌，同一种子结果完全可复现。
- 成功样本归入 `success` 失败类型层，与失败层一样参与分层与比例统计。
