# 行内引用证据版本服务（Go 1.24 纯标准库）

生成内容的行内引用在**悬停、展开、跳转**三种交互下都解析到同一个被固定的证据版本；
生成句与引用的证据版本由本 Go 1.24 标准库服务接管；受影响句子的重生成通过**本地 mock
服务**获得。来源更新后引用被标记为**过期**并可重生成，复制文本保留**稳定来源标识**，
所有状态（含过期标记与复制标识所用数据）实时同步到 JSON 文件。

## 运行

需要两个进程：本地 mock 生成器 + 主服务。

```bash
# 1) 本地 mock 生成器（重生成句从此获得）
go run ./cmd/mockgen -addr 127.0.0.1:8091

# 2) 主服务（证据版本、过期、复制、页面、JSON 持久化）
go run ./cmd/server -addr 127.0.0.1:8090 -data data -mock http://127.0.0.1:8091
```

打开 http://127.0.0.1:8090/ 查看生成文档与行内引用。

## 关键设计

- **同一证据版本**：引用 `Citation.EvidenceID` 固定一条不可变的 `Evidence` 记录；
  悬停卡 `/hover/{id}`、回跳页 `/back/{id}`、跳转接口 `GET /api/citations/{id}`
  全部走同一个 `Service.ResolveEvidence` 解析路径。
- **内容寻址证据**：`Evidence.ID = HashEvidence(...)`，由来源 ID、版本、精确定位和
  摘录文本哈希得到，相同快照永远得到相同版本。
- **来源更新与过期**：`POST /api/sources/{id}/refresh` 生成新版本证据，旧证据写入
  `superseded_by`（仍可读），所有引用该来源的句子引用被置 `stale=true` 并落盘。
- **本地 mock 重生成**：`POST /api/documents/{doc}/sentences/{sen}/regenerate`
  经 HTTP 调用 `cmd/mockgen`，把引用重新固定到最新证据并清除过期标记。
- **复制保留稳定标识**：`GET /api/documents/{id}/copy` 输出带编号的纯文本，参考区
  含 `source=<稳定ID> v<版本> evidence=<证据ID> attachment=... page/line/chars`，
  过期引用追加 `[STALE ...]`。
- **附件精确定位**：`/attachment/{id}?page=&line=&start=&end=` 渲染附件并高亮
  精确字符区间；`GET /api/attachments/{id}` 返回原始字节。
- **JSON 同步**：每次变更通过临时文件 + 原子 rename 写入 `sources.json`、
  `evidence.json`、`documents.json`、`attachments.json`、`events.json`。

## HTTP 接口

| 方法 | 路径 | 作用 |
| --- | --- | --- |
| GET | `/api/documents/{id}` | 生成文档（句 + 行内引用） |
| GET | `/api/citations/{id}` | 统一证据解析（悬停/展开/跳转共用） |
| GET | `/api/evidence/{id}` | 单条证据记录 |
| POST | `/api/sources/{id}/refresh` | 来源更新，标记引用过期 |
| POST | `/api/documents/{d}/sentences/{s}/regenerate` | 经本地 mock 重生成 |
| GET | `/api/documents/{id}/copy` | 复制文本（稳定来源标识） |
| GET | `/api/attachments/{id}` | 附件原始内容 |
| GET | `/hover/{id}` `/back/{id}` `/attachment/{id}` | 可读页面 |

## 测试

```bash
go test ./...
```
