# 客户用量导出 · Usage Ledger

面向客户租户的用量汇总与导出页。页面按「日期 + 功能 + 模型」汇总调用、Token、缓存与工具费用，并展示不可变导出历史、迟到数据补充版本和口径快照。

## 运行

```bash
go test ./...
go run . -addr 127.0.0.1:8080
```

打开 <http://127.0.0.1:8080>。默认租户为 `tenant_alpha`，也可通过 `-tenant` 或 `USAGE_TENANT_ID` 指定。应用只使用 Go 1.24 标准库，无第三方依赖。

## 实现要点

- **维度汇总**：按 `occurredAt` 所在自然日（口径时区）、功能、模型分组；调用数、输入/输出 Token、缓存命中 Token、工具费用均由 Go 服务端计算结果。
- **费用口径**：调用费、非缓存 Token 费、缓存费由口径费率和汇总值计算；工具费按上游提供的微元累加。金额以微元存储，展示到分。
- **租户隔离**：`data/usage_events.json` 与 `data/late_events.json` 是本地 mock 上游响应，包含多个租户；服务端只读取固定当前租户并过滤全部输出，接口不接受客户端切换租户。
- **口径绑定**：`data/caliber_versions.json` 保存版本化口径。每次导出按 `generatedAt` 选择当时生效的最新版本，并把版本、费率、规则、`effectiveFrom` 与 `boundAt` 冻结进 JSON/CSV。
- **迟到补充**：`data/late_events.json` 持久化迟到事件。基准导出生成后到达的迟到数据只会进入新补充版本，旧文件保持原字节不变。
- **不可变导出**：文件使用唯一 ID 和排他创建，`data/exports/index.json` 只追加版本记录，不自动替换历史导出。

## 导出文件

每次导出同时生成：

- `data/exports/<id>.json`：完整汇总、分组明细、租户、生成时点、口径快照、迟到事件与源事件 ID。
- `data/exports/<id>.csv`：顶部带生成时点、口径版本/生效时间/绑定时点、口径规则与迟到说明；下方为分组明细。

页面上的导出记录提供 JSON/CSV 下载与详情查看。下载接口会再次校验导出所属租户，跨租户请求返回 404。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/dashboard` | 当前租户汇总、明细、迟到状态、口径与导出历史 |
| `POST` | `/api/exports` | 生成导出；`kind=auto` 时有迟到增量则自动生成补充版本 |
| `GET` | `/api/exports/{id}` | 查看某次不可变导出的完整 JSON |
| `GET` | `/api/exports/{id}/download/{json,csv}` | 下载导出文件 |
| `POST` | `/api/demo/late-arrival` | 向当前租户的迟到 JSON 写入一条本地 mock 样例 |

## 数据与测试

`data/` 下的运行数据可直接编辑；应用启动时加载。测试覆盖聚合与费率、口径生成时点选择、旧文件不可变、迟到补充版本和跨租户下载隔离：

```bash
go vet ./...
go test ./...
```
