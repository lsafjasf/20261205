# 20261205

Repository initialized for 20261205.

## 跨设备会话恢复与同步

本项目实现跨设备恢复会话的同步后端，只使用 Go 1.24 标准库（`net/http`、
`encoding/json`、`sync`、`crypto/sha256` 等），无任何第三方依赖。

### 同步范围

- **落入 Go 标准库后端同步**：消息（按段落拆分）、附件引用、模型版本、未完成工具步骤。
- **仅本地 mock**：未完成的模型计划保存在每台设备本地的 `plans.json` 中，
  `SyncRequest` 不含任何计划字段，不会上传到同步后端。
- **持久化**：服务端状态全部落到 JSON 文件，写入采用临时文件 + 原子 rename。

### 冲突合并规则

旧设备继续编辑后，新设备不会静默覆盖，而是基于设备上次同步的修订快照做三路合并：

- **段落级合并**：双方都修改同一段落时生成 `paragraph` 冲突，临时保留本地值；
  仅一方修改时自动应用；各自新增的段落取并集。
- **工具副作用分别合并**：工具步骤状态三路比较，状态分歧生成 `tool_status` 冲突；
  副作用按幂等 ID 追加并按指纹去重，同 ID 不同指纹生成 `tool_effect` 冲突，
  避免副作用被重复执行。
- **附件引用**：按 ID 取并集，同一附件指向不同存储地址时生成 `attachment` 冲突。
- **模型版本**：双方切到不同版本时生成 `model_version` 冲突。
- 所有冲突以确定性 ID 去重，必须在冲突页人工裁决（保留本地 / 采用远端），
  未解决冲突不会被后续同步静默覆盖。

### 设备日志与最后同步时间

- 每次创建、同步、决议都会写设备操作日志，日志条目以 `EntryID` 幂等去重，
  重放同一操作不产生重复项。
- 每次成功同步更新该设备的 `lastSyncAt`。
- 设备日志与最后同步时间去重后统一落到 `devices.json`；会话、修订快照和冲突落到
  `sessions.json`；本地模型计划落到 `plans.json`。

### 目录结构

- `internal/session`：领域模型、三路合并、冲突决议应用。
- `internal/store`：JSON 持久化、修订快照环、设备日志去重。
- `internal/server`：`net/http` 路由、JSON API、可读 HTML 冲突页。
- `internal/client`：模拟单台设备的同步客户端（跟踪 base revision）。
- `internal/mockplan`：未完成模型计划的本地 mock 存储。
- `cmd/server`：HTTP 服务入口；`cmd/demo`：进程内端到端演示。

### HTTP API

所有同步请求需带 `X-Device-Id` 头标识设备。

- `POST /sessions`：创建会话。
- `GET /sessions/{id}`：读取会话最新修订（新设备首次恢复）。
- `POST /sessions/{id}/sync`：上传 `{"baseRevision":N,"local":{...}}`，
  服务端取 base 快照做三路合并，返回合并后会话和全部冲突。
- `GET /sessions/{id}/conflicts`：`Accept: application/json` 返回冲突数据，
  `Accept: text/html` 返回可阅读、可直接决议的冲突页。
- `POST /sessions/{id}/conflicts/{conflictId}/resolve`：
  决议 `{"resolution":"local" | "remote"}`，表单提交同样支持。
- `GET /devices/{deviceId}`：查看该设备最后同步时间与去重后的操作日志。
- `GET /devices`：列出全部设备状态；`GET /healthz`：健康检查。

### 运行方式

```bash
go test ./...          # 单元测试 + HTTP 集成测试
go run ./cmd/demo      # 端到端演示（双设备并发编辑、冲突、决议、去重落盘）
go run ./cmd/server -addr :8080 -data ./data
```

启动服务后，冲突页地址为
`http://127.0.0.1:8080/sessions/{sessionId}/conflicts`（浏览器直接打开即为 HTML）。
