# 模型退役日历

一个只依赖 **Go 1.24 标准库** 的模型生命周期管理服务。它把模型退役日期与提示词、工具、评测、应用关联起来，提前模拟依赖缺口，并提供可暂停、可回滚、可验证的迁移批次。

## 启动

```bash
go run ./cmd/retirementd
```

默认监听 `:8080`，数据写入 `./data`。打开 <http://localhost:8080> 使用日历页面。

可用参数或环境变量：

```bash
go run ./cmd/retirementd -addr 127.0.0.1:9000 -data ./data -probe-url http://127.0.0.1:9000/mock/probe
# 或
ADDR=:9000 DATA_DIR=./data go run ./cmd/retirementd
```

未指定 `-probe-url` / `PROBE_URL` 时，服务会自动把能力探测接到本进程的 `/mock/probe`。首次启动会生成一组可直接体验的示例模型和依赖。

运行测试：

```bash
go test ./...
go test -race ./...
```

## 关键规则

- **日历可维护**：页面可新增、编辑、删除模型版本，直接修改退役日期，也可维护依赖、目标模型与所需能力。
- **提前模拟缺口**：`POST /api/gaps/simulate` 按指定日期评估每个依赖剩余天数、目标能力、迁移状态和阻断原因，并生成 JSON 快照。
- **未知不等于兼容**：能力探测返回 `unknown`、探测失败，或目标模型未声明所需能力时，都判为不兼容；只有明确 `compatible` 才允许启动迁移。
- **迁移批次状态机**：`draft → running ↔ paused → verified`，任一已运行批次可回滚到基线；暂停后已迁移请求走目标模型，未迁移请求仍走旧模型。
- **请求路由**：`/api/route` 根据依赖迁移状态决定服务模型。只有批次运行中、暂停中或已验证且依赖明确为 `migrated` 时才使用目标模型，其他异常状态安全回退旧模型。
- **下线门禁**：旧模型仍有未迁移依赖，或存在未验证的迁移批次时，`/api/models/{id}/decommission` 会被拒绝。
- **旧值快照**：迁移批次创建和每次动作、缺口模拟、模型/依赖维护、模型下线都会写独立 JSON 文件；批次 `baseline` 与快照 `before` 保留操作前值，回滚直接使用基线。
- **本地 mock**：`GET|POST /mock/probe?model=...` 返回确定性的能力结果；模型编辑页可设置 `mock.status`、未知能力和延迟，方便模拟探测源不确定。

## 数据文件

```text
data/
├── state.json                  # 当前模型、依赖、批次和快照索引
└── snapshots/
    └── 20261205T...-gap-....json
```

快照文件结构：

```json
{
  "id": "snap-...",
  "kind": "migration_batch",
  "subject": "batch-...",
  "created_at": "2026-12-05T...",
  "before": { "旧依赖、批次或完整状态": "..." },
  "after": { "新状态": "..." },
  "metadata": { "operation": "rollback" }
}
```

写入使用临时文件加原子重命名，避免进程中断留下半截 JSON。

## API 摘要

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `GET` | `/api/state` | 当前完整状态 |
| `GET/POST` | `/api/models` | 模型日历列表 / 新增 |
| `PUT/DELETE` | `/api/models/{id}` | 维护模型或退役日期 / 删除 |
| `POST` | `/api/models/{id}/decommission` | 验证迁移后下线旧模型 |
| `GET/POST` | `/api/dependencies` | 依赖列表 / 新增 |
| `PUT/DELETE` | `/api/dependencies/{id}` | 维护 / 删除依赖 |
| `GET` | `/api/gaps?as_of=YYYY-MM-DD` | 实时缺口报告（不落快照） |
| `POST` | `/api/gaps/simulate` | 缺口模拟并生成 JSON 快照 |
| `GET/POST` | `/api/batches` | 批次列表 / 创建 |
| `POST` | `/api/batches/{id}/start` | 能力预检后迁移全部依赖 |
| `POST` | `/api/batches/{id}/pause` | 暂停批次 |
| `POST` | `/api/batches/{id}/resume` | 继续批次并重新预检 |
| `POST` | `/api/batches/{id}/rollback` | 按基线回滚 |
| `POST` | `/api/batches/{id}/verify` | 下线前验证 |
| `GET/POST` | `/api/probe?model_id=...&capabilities=a,b` | 能力兼容性探测 |
| `GET/POST` | `/api/route?dependency_id=...` | 请求模型路由检查 |
| `GET` | `/api/snapshots` | 快照索引 |
| `GET` | `/api/snapshots/{id}` | 快照 JSON |
| `GET/POST` | `/mock/probe?model=...` | 本地能力探测 mock |

## 目录

```text
cmd/retirementd/      服务入口
internal/domain/      数据模型、校验、保守兼容判定
internal/store/       state.json 与原子 JSON 快照
internal/service/     日历、缺口、批次、路由、下线门禁
internal/probe/       本地 mock 与 HTTP 探测器
internal/httpapi/     API、页面与静态资源
```
