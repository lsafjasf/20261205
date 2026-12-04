# 多模态资料上传服务

纯 Go 1.24 标准库实现的多模态资料上传页后端（无第三方依赖）：上传图片、
音频、文档时先校验**真实类型、大小、权限**，再分别进入三条解析队列；
多模态格式识别与解析由本地 mock 产出。文件损坏或扫描失败时保留原文件
和错误位置，支持对单个附件独立重试，不影响同批其他内容；上传页按角色
返回不同响应；损坏位置与重试状态持久化到 JSON 文件。

## 架构

| 包 | 职责 |
| --- | --- |
| `internal/validate` | 真实类型嗅探（`net/http.DetectContentType` + 魔数）、大小与权限校验 |
| `internal/rbac` | viewer / uploader / admin 角色与按媒体类型的授权表 |
| `internal/config` | 各类大小上限、队列容量、尝试次数（支持环境变量覆盖） |
| `internal/store` | 原文件落盘（`os.Root` 受限访问）+ JSON 状态原子持久化 |
| `internal/mockscan` | 本地 mock：格式识别（`image`/`archive` 标准库解码）、损坏扫描、解析重试 |
| `internal/queue` | image / audio / document 三条独立队列与 worker、单项重试 |
| `internal/server` | HTTP 路由、按权限塑形的批量响应、内嵌上传页 |

## 校验规则

- 真实类型：只信任文件头字节，不信任扩展名或客户端声明类型；伪装文件
  （如 PNG 字节改名为 `.pdf`）按真实字节归类。
- 大小：图片默认 10MB、音频 30MB、文档 20MB，超限返回 `413`。
- 权限：viewer 禁止上传；uploader 仅图片/音频；admin 全部允许，
  越权返回 `403`。

## 解析队列与失败处理

- 三类附件分别进入 `image-queue`、`audio-queue`、`document-queue`，
  各自有独立 worker，互不阻塞。
- 扫描阶段：
  - `MOCK_CORRUPT:` / `MOCK_TRUNCATED` → 永久失败，记录字节偏移等错误位置；
  - `MOCK_SCAN_FAIL` → 可重试失败，原文件保留；
  - 扫描超时 → `SCAN_TIMEOUT`，可重试。
- 解析阶段：含 `MOCK_PARSE_RETRY` 的文件第 1 次失败、第 2 次成功，
  用于演示多模态解析失败后的单独重试。
- 重试只重新入队指定附件，同批其他附件状态完全不受影响；
  损坏文件也允许重试，扫描会确定性地再次报出同一错误位置。
- 原文件始终保留在 `data/files/<kind>/<id>`，状态写入
  `data/state.json`（临时文件 + fsync + rename 原子替换），重启自动恢复。

## HTTP 接口

角色通过 `X-Role` 头或 `?role=` 查询参数传入。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/capabilities` | 当前角色允许的类型、大小上限、重试权限 |
| POST | `/api/uploads` | multipart 字段 `files` 批量上传，逐项返回结果 |
| GET | `/api/attachments?batchId=` | 查询批次内各附件状态与错误位置 |
| GET | `/api/attachments/{id}` | 查询单个附件 |
| POST | `/api/attachments/{id}/retry` | 单独重试一个附件 |
| GET | `/` | 内嵌上传页（原生 HTML/JS，无构建步骤） |

批量响应按结果塑形：全部接受 `201`、部分拒绝 `207`、全部被拒 `403`；
单项中权限拒绝为 `403`、类型不支持为 `415`、超大小为 `413`。

## 运行与验证

```bash
# 本机若为更高版本 Go，固定使用本地工具链即可（go.mod 声明 go 1.24）
export GOTOOLCHAIN=local
go test ./...
go run ./cmd/server            # 默认监听 :8080，数据目录 ./data

# 自定义端口与数据目录
UPLOAD_ADDR=:19092 UPLOAD_DATA_DIR=/tmp/upload-data go run ./cmd/server
```

端到端示例（可在文件内容中嵌入 mock 标记驱动失败场景）：

```bash
curl -X POST "http://127.0.0.1:8080/api/uploads?role=uploader" \
  -F "files=@real.png" -F "files=@voice.flac"
curl -X POST "http://127.0.0.1:8080/api/attachments/<id>/retry?role=uploader"
```

可调环境变量：`UPLOAD_IMAGE_MAX_MB`、`UPLOAD_AUDIO_MAX_MB`、
`UPLOAD_DOC_MAX_MB`、`UPLOAD_*_WORKERS`、`UPLOAD_*_QUEUE`、
`UPLOAD_*_ATTEMPTS`、`UPLOAD_MAX_BODY_MB`。

## 说明

- 全部能力仅使用 Go 1.24 标准库：`net/http`、`net/http.DetectContentType`、
  `image/*`、`archive/zip`、`archive/tar`、`encoding/json`、`os.Root`、
  `log/slog`、`mime/multipart` 等，无任何第三方模块。
- mock 标记是字节串夹具：`MOCK_CORRUPT:`、`MOCK_TRUNCATED`、
  `MOCK_SCAN_FAIL`、`MOCK_PARSE_RETRY`，生产环境替换为真实扫描/解析实现时
  只需改 `internal/mockscan`，队列与状态机无需变动。
