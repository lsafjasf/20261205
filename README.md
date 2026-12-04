# 敏感对话数据保留策略模拟器

按**用户、租户、功能**预览提示词、附件、派生摘要的删除时间、恢复窗口和硬清除范围。实现仅使用 **Go 1.24 标准库**，策略、模拟状态、删除时间、恢复窗口和清除账本全部保存在 JSON 文件中。

核心保证：

- 字段级策略继承：`用户 > 租户 > 功能 > 默认`。
- 每个对象都有 `delete_at`、`recovery_window`、`purge_at` 和策略来源。
- 策略变更后重新计算全部受影响对象，并输出新恢复窗口。
- 已执行清除写入不可变账本；策略回滚或重新模拟都不会恢复这些对象。
- 可生成本地 mock 数据、清除范围样例和独立 HTML 策略页。

## 快速开始

```bash
go run ./cmd/retention-sim init \
  --state out/state.json --seed 2026-12-05T00:00:00Z

go run ./cmd/retention-sim preview \
  --state out/state.json --now 2026-12-05T12:00:00Z \
  --out out/retention-schedule.json \
  --page out/policy-page.html
```

完整演示（策略变更 -> 清除 -> 回滚 -> 再次预览）：

```bash
bash scripts/demo.sh
```

生成的主要文件：

| 文件 | 内容 |
| --- | --- |
| `out/state.json` | 当前策略、历史策略、mock 对象、不可变清除账本 |
| `out/mock-dataset.json` | 本地确定性 mock 数据与基线策略 |
| `out/retention-schedule-baseline.json` | 策略变更前的基线三视图 |
| `out/retention-schedule.json` | 按租户/用户/功能分组的删除时间与恢复窗口 |
| `out/policy-change.json` | 策略变更影响对象、前后时间窗、新恢复窗口 |
| `out/purge-scope-sample.json` | 本次清除范围样例（dry-run 或已执行） |
| `out/purge-executed.json` | 实际执行清除的范围与账本结果 |
| `out/rollback-change.json` | 回滚影响报告；包含不可变清除提示 |
| `out/policy-page-baseline.html` | 变更前策略页 |
| `out/policy-page.html` | 独立静态策略页，可打印或导出 PDF |

## 时间模型

对每个对象：

```text
delete_at          = created_at + retention
recoverable_until  = delete_at + recovery_window
purge_at           = recoverable_until
```

```text
now < delete_at             -> active          生效中
delete_at <= now < purge_at -> pending_delete  已删除，仍在恢复窗口
now >= purge_at             -> purge_due       可执行硬清除
purge ledger 中存在         -> purged          已清除，不可恢复
```

`purge` 默认只生成范围样例；加 `--execute` 才会写入账本。`--include-pending` 把恢复窗口内的对象也纳入范围，`--force` 纳入全部未清除对象（需谨慎使用）。

## 策略 JSON

`apply --policy` 接受字段级变更文档，未声明的字段保留原值，`null` 可删除某个作用域覆盖：

```json
{
  "reason": "缩短指定用户提示词留存",
  "defaults": { "prompt": "336h", "attachment": "168h", "summary": "720h", "recovery": "72h" },
  "features": {
    "support-assistant": { "attachment": "72h", "recovery": "48h" }
  },
  "tenants": {
    "globex": { "summary": "168h", "recovery": "24h" }
  },
  "users": {
    "u-1002": { "prompt": "6h", "recovery": "12h" }
  }
}
```

默认策略必须包含四类字段：`prompt`、`attachment`、`summary`、`recovery`。作用域覆盖可以只写部分字段，其余字段按优先级继承。

## 命令

```bash
# 初始化确定性 mock 状态
go run ./cmd/retention-sim init --state out/state.json --seed <RFC3339>

# 单独导出本地 mock
go run ./cmd/retention-sim mock --out out/mock-dataset.json --seed <RFC3339>

# 预览；可按租户、用户、功能或类型过滤
go run ./cmd/retention-sim preview --state out/state.json --now <RFC3339> \
  --out out/retention-schedule.json --page out/policy-page.html \
  --tenant acme --user u-1002 --feature support-assistant --kind prompt

# 应用策略变更并重新计算影响
go run ./cmd/retention-sim apply --state out/state.json --now <RFC3339> \
  --policy examples/policy-shorten-user-prompts.json --out out/policy-change.json

# 回滚到历史修订；已清除对象不会恢复
go run ./cmd/retention-sim rollback --state out/state.json --now <RFC3339> \
  --revision 1 --out out/rollback-change.json

# 生成清除范围样例；加 --execute 执行
go run ./cmd/retention-sim purge --state out/state.json --now <RFC3339> \
  --out out/purge-scope-sample.json

# 单独生成策略页
go run ./cmd/retention-sim page --state out/state.json --now <RFC3339> \
  --out out/policy-page.html
```

## 输出结构

- `retention-schedule.json`：顶层 `summary`，以及 `tenants`、`users`、`features` 三个完整视图；每个对象含 `retention_source`、`delete_at`、`recovery_window`、`purge_at`、`status`。
- `policy-change.json`：`affected` 列出所有时间窗变化对象，包含 `before`、`after`、`new recovery_window`、`direction`；`immutable_purged` 列出已清除但策略变化本会影响的对象，`restored` 恒为 `false`。
- `purge-scope-sample.json`：按租户/用户/功能分组的清除候选，`executed` 标明这是样例还是已执行；执行后状态来自 `state.json` 中的账本。
- `policy-page.html`：内联 CSS/JS，无外部依赖，包含策略矩阵、统计、三视图明细与筛选框。

## Mock 数据

`internal/mock` 使用固定种子的 `math/rand/v2` 生成：

- 3 个租户、6 个用户、4 个功能；
- 每个用户/功能/类型 1 个对象，共 72 个提示词、附件、摘要；
- 基线策略包含功能、租户、用户三级覆盖，能直接观察字段级继承；
- 对象创建时间相对参考时间分布，覆盖生效中、恢复窗口、待硬清除等状态。

## 测试与结构

```bash
go test ./...
go vet ./...
```

```text
cmd/retention-sim/       CLI 与端到端测试
internal/retention/      策略继承、时间窗、变更影响、不可逆清除
internal/mock/           确定性本地 mock
internal/store/          JSON 原子读写与校验
internal/page/           独立 HTML 策略页
```
