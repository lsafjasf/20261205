# 20261205

Repository initialized for 20261205.

## AI 功能访问评审服务

Go 1.24 标准库实现（仅 `net/http` / `encoding/json` 等，无第三方依赖）。

### 运行

```sh
go run .          # 监听 :8091，打开 http://localhost:8091
```

### 功能

- 评审页按 **租户 / 角色 / 数据等级** 展示可用能力（`static/index.html`）
- 申请扩展权限时展示 **影响范围** 与 **到期策略**（来自本地 mock `data/mock.json`）
- 审批通过 **仅影响新会话**；历史会话保持创建时的授权快照
- 撤销 **立即生效**（所有会话实时标记），并保留审计记录
- 审批记录、新会话授权、撤销记录同步持久化到 `data/store.json`

### API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/catalog` | 能力清单（含影响范围、到期策略） |
| GET | `/api/capabilities?tenant=&role=&dataLevel=` | 当前身份可用能力 |
| GET | `/api/permissions?tenant=&role=` | 权限页读取（基线 + 全部申请） |
| POST | `/api/requests` | 申请扩展权限 |
| POST | `/api/requests/{id}/approve` `/reject` `/revoke` | 评审与撤销 |
| POST | `/api/sessions` | 开启新会话（快照当前授权） |
| GET | `/api/sessions` | 会话列表（实时套用撤销状态） |
| GET | `/api/audit` | 审计日志 |
