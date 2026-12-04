# 套餐权益模拟器（entitlementsim）

预览套餐 **升级、降级、停用、临时授权** 对模型、上下文窗口、工具和并发额度的影响。

- 仅使用 Go 1.24 标准库，无任何第三方依赖
- 模型/工具/套餐能力差异全部来自本地 mock（`internal/mockdata/catalog.json`，`embed` 内嵌）
- 模拟结果只做预览，`productionTouched=false`，绝不直接修改生产权益
- 权益须审批通过后才生成正式变更记录并生效；被拒绝的模拟不触生产
- 运行中任务按**启动快照**锁定的权益跑完，套餐变更只影响新任务
- 启动快照、模拟结果、正式变更记录、账户状态均以 JSON 文件持久化
- 模拟页 HTML 完全由模拟结果 JSON 渲染输出

## 目录结构

```
cmd/entitlementsim/      CLI 入口与子命令
internal/domain/         领域模型、有效权益合并规则
internal/mockdata/       本地 mock 数据（embed JSON）与目录加载
internal/store/          JSON 文件存储（原子写）
internal/engine/         模拟引擎、任务快照服务、审批服务
internal/report/         模拟页 HTML 渲染（html/template）
```

数据目录（默认 `./data`，可用 `-data` 或 `ENTITLEMENT_SIM_DATA` 覆盖）：

```
accounts/     账户生产权益状态
snapshots/    任务启动快照 JSON
tasks/        任务记录
simulations/  模拟结果 JSON（模拟页唯一数据源）
changes/      审批通过后的正式变更记录 JSON
reports/      渲染输出的 HTML 模拟页
```

## 快速开始

```bash
go build ./...
go run ./cmd/entitlementsim init -account acct-demo -plan p-pro

# 启动一个任务，立即固化启动快照
go run ./cmd/entitlementsim task start -account acct-demo -model m-pro

# 四类模拟（只预览，不触生产）
go run ./cmd/entitlementsim simulate -account acct-demo -op upgrade    -plan p-ultra
go run ./cmd/entitlementsim simulate -account acct-demo -op downgrade  -plan p-free
go run ./cmd/entitlementsim simulate -account acct-demo -op deactivate
go run ./cmd/entitlementsim simulate -account acct-demo -op temp_auth \
  -models m-ultra -tools t-vision -context 200000 -concurrency 10 -ttl 72h -reason "临时项目"

# 审批：通过才生成 changes/*.json 并让权益生效；拒绝不触生产
go run ./cmd/entitlementsim approve -id <模拟ID>
go run ./cmd/entitlementsim reject  -id <模拟ID> -reason "不满足风控"

# 列表与模拟页
go run ./cmd/entitlementsim simulations
go run ./cmd/entitlementsim changes
go run ./cmd/entitlementsim render -id <模拟ID>
go run ./cmd/entitlementsim serve -addr 127.0.0.1:8080
```

也可以直接运行 `./scripts/demo.sh` 查看完整演示流程。

## 关键规则

- **升级/降级**：按 mock 套餐 `rank` 校验方向，目标与当前相同或方向错误会被拒绝。
- **停用**：投影权益全部清零，运行中任务仍按启动快照跑完，期间不允许新建任务。
- **临时授权**：在基础权益上叠加模型/工具（并集），上下文与并发取最大值；到期后自动恢复基础权益，过期记录保留审计。
- **审批漂移校验**：审批时若生产套餐、状态或有效权益相对模拟基线发生变化，审批被拒绝，需重新模拟。
- **生产唯一写入口**：只有 `approve` 会写账户状态并生成正式变更记录，模拟与拒绝路径均不触生产。

## 测试

```bash
go test ./...
```
