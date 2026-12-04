# 隔离附件控制台

面向不可信附件的隔离扫描与人工复核应用。附件在进入模型上下文前，先在隔离区完成宏、隐藏指令和伪装文件检测；扫描不通过或扫描失败时采用失败关闭策略，附件不会进入模型上下文。

实现仅使用 **Go 1.24 标准库**，无第三方依赖。指令识别与风险摘要由本机回环地址上的 mock HTTP 服务返回。

## 运行

```bash
go run ./cmd/attachmentshield
```

打开 <http://127.0.0.1:8080>。

可选参数：

```bash
go run ./cmd/attachmentshield \
  -addr 127.0.0.1:8080 \
  -data ./var \
  -mock-url http://127.0.0.1:9090
```

- `-addr`：HTTP 监听地址，也可用 `ADDR`。
- `-data`：隔离区与 `records.json` 所在目录，也可用 `DATA_DIR`，默认 `var`。
- `-mock-url`：外部本地 mock 的 base URL，也可用 `MOCK_URL`；省略时自动启动进程内本地 mock。

进程内 mock 同时挂载在 `/mock/v1/analyze`，便于检查本地判别结果。

## 安全流程

1. 上传文件先写入 `var/quarantine/`，文件权限为 `0600`，不执行内容。
2. 使用标准库 `archive/zip`、`encoding/xml`、`encoding/json`、`html`、压缩流解析等完成隔离解析。
3. 检测：
   - VBA 宏工程 `vbaProject.bin`、旧式 OLE 宏流、RTF 内嵌对象。
   - Office 隐藏文本（`w:vanish`、白色/极小字号、隐藏工作表、备注/元数据/XML 注释）。
   - HTML 隐藏元素与注释、PDF 元数据/不可见渲染文本、Unicode Tag 隐藏通道。
   - 扩展名与文件签名不一致的伪装文件。
4. 候选文本提交本地 mock；mock 返回指令命中与风险摘要。
5. 任一阻断项、解析失败或 mock 不可用，均判定为 `blocked`，`context_eligible=false`。
6. 扫描结论、隔离路径、mock 摘要、复核状态原子写入 `records.json`。

安全文本可进入 `/api/context`；所有被阻断、扫描失败或未通过资格检查的记录都会被上下文接口排除。

## 页面与 API

| 路径 | 说明 |
| --- | --- |
| `GET /` | 附件队列、上传入口、上下文白名单 |
| `GET /attachments/{id}` | 可回读的扫描复核页 |
| `POST /attachments/{id}/review` | 提交人工复核申请（表单） |
| `POST /api/attachments` | multipart 上传，字段名 `attachment` |
| `GET /api/attachments` | 全部附件记录 |
| `GET /api/attachments/{id}` | 完整扫描记录 |
| `POST /api/attachments/{id}/review` | JSON 复核申请，body 可含 `note` |
| `GET /api/context` | 仅返回允许进入模型上下文的附件 |
| `GET /api/records` | 完整 `records.json` 快照 |
| `POST /mock/v1/analyze` | 本地 mock 指令识别接口 |
| `GET /healthz` | 健康检查 |

复核申请不会修改扫描结论，也不会解除上下文排除；原始文件始终保留在隔离区。

## 记录格式

`records.json` 顶层包含 `version`、`updated_at`、`records`。每条记录保留扫描结论和隔离位置，例如：

```json
{
  "id": "att_...",
  "original_name": "report.docx",
  "quarantine_path": "/.../var/quarantine/att_....docx.quarantine",
  "quarantine_relative_path": "quarantine/att_....docx.quarantine",
  "conclusion": "blocked",
  "risk_level": "high",
  "context_eligible": false,
  "findings": [{"code": "macro_vba", "severity": "high", "blocking": true}],
  "mock_analysis": {"provider": "local-mock-v1", "summary": "..."},
  "review": {"status": "requested", "note": "...", "requested_at": "..."}
}
```

## 测试

```bash
go test ./...
```

测试覆盖安全放行、伪装文件、VBA 宏、DOCX/HTML 隐藏指令、Unicode Tag 通道、mock 故障关闭、JSON 持久化、复核回读与上下文排除。
