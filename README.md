# 图像理解校准台

一个只依赖 **Go 1.24 标准库** 的图片区域标注服务。识别结果由本地 mock
提供，原图由 `image` / `image/png` 在运行时生成；浏览器把区域框和说明叠加在
原图像素坐标上，用户可以逐区域确认、删除、补充文字。

```bash
go run ./cmd/server
# 打开 http://localhost:8080/
```

可选参数：

```bash
go run ./cmd/server -addr :8099 -data /tmp/annotation-data
# 也可以使用环境变量 ADDR / DATA_DIR
```

## 核心行为

- **原图坐标**：每个区域的 `bbox` 都是原图像素坐标 `(x, y, width, height)`，
  示例原图固定为 `1600×1000`。前端只用百分比把同一组坐标映射到显示尺寸，
  不修改坐标；指针移动时会实时换算并显示原图 `X/Y` 像素位置。
- **逐区域人工操作**：确认会把当前区域冻结为人工快照；补充文字写入
  `reviews.json`；删除会持久化人工删除状态。
- **重新识别保护**：重新识别会读取 mock 的新一轮结果，但已确认区域的文字、
  坐标、标签从人工快照恢复，不会被新结果覆盖；人工删除的区域也不会被复活。
- **图片版本失效**：激活新图片版本时，旧版本全部人工记录被移入
  `invalidations.json`，旧版本工作区不再返回这些引用。携带旧 `baseVersion`
  的提交会返回 `409 stale_region_reference`。
- **可核验服务**：`/services` 是可视服务清单，`/api/services` 是 JSON 版本；
  都会列出区域标注页并返回标注页、JSON 存储、区域边界、图片尺寸四项实时检查。

## JSON 数据

默认数据目录是 `data/`，每次写入使用临时文件 + 原子替换。

`data/reviews.json` 保存当前有效的人工记录：

```json
{
  "schemaVersion": 1,
  "records": [
    {
      "imageId": "harbor",
      "imageVersion": "v1",
      "regionId": "sun",
      "confirmed": true,
      "deleted": false,
      "textOverride": "人工确认：右上方的落日清晰可见。",
      "region": {
        "id": "sun",
        "label": "落日",
        "text": "人工确认：右上方的落日清晰可见。",
        "bbox": { "x": 1030, "y": 120, "width": 300, "height": 300 },
        "confidence": 0.97,
        "status": "confirmed"
      }
    }
  ]
}
```

`data/invalidations.json` 保存版本切换产生的失效归档，包含失效原因、新旧版本
和每个旧区域引用的快照。归档为追加式记录，不会回填到新版本。

`data/runtime.json` 只保存当前图片版本和识别轮次。人工状态永远不放在这里。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/` | 区域标注页 |
| `GET` | `/services` | 可核验服务清单页 |
| `GET` | `/api/services` | 服务清单、检查项、JSON 文件状态 |
| `GET` | `/api/health` | 健康检查 |
| `GET` | `/healthz` | 纯文本存活探针 |
| `GET` | `/api/catalog` | mock 图片与版本列表 |
| `GET` | `/api/images/{imageID}` | 工作区：区域、人工状态、统计 |
| `POST` | `/api/images/{imageID}/recognize` | 新一轮识别，保护人工确认 |
| `PATCH` | `/api/images/{imageID}/regions/{regionID}` | 区域人工操作 |
| `POST` | `/api/images/{imageID}/version` | 激活图片版本并失效旧引用 |
| `GET` | `/api/images/{imageID}/versions/{version}/image` | 原图 PNG |

人工操作请求示例：

```bash
# 确认并补充文字
curl -X PATCH http://localhost:8080/api/images/harbor/regions/sun \
  -H 'Content-Type: application/json' \
  -d '{"baseVersion":"v1","action":"confirm","text":"人工确认的落日说明"}'

# 重新识别
curl -X POST http://localhost:8080/api/images/harbor/recognize \
  -H 'Content-Type: application/json' \
  -d '{"baseVersion":"v1"}'

# 切换图片版本：v1 的人工引用随即失效
curl -X POST http://localhost:8080/api/images/harbor/version \
  -H 'Content-Type: application/json' \
  -d '{"baseVersion":"v1","version":"v2"}'
```

`action` 支持 `confirm`、`edit`、`delete`、`restore`。所有写操作都要求
`baseVersion`，用于拦截旧页面提交的旧区域引用。

## 本地 mock

- `harbor/v1`：落日、远山、帆船、松树、灯塔。
- `harbor/v2`：夕阳左移，新增风力发电机和风筝。
- 第二轮识别会新增“飞鸟”区域，并更新未确认区域的说明，用于演示
  “新识别结果到达时人工确认保持不变”。

原图由 `internal/scene` 使用 Go 标准库绘制，区域 bbox 与该原图像素空间完全
一致；PNG 尺寸由服务清单实时解码校验。

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖：确认区域不被重识别覆盖、删除不复活、JSON 重开持久化、版本切换
归档旧引用、旧提交 409、原图 PNG 尺寸、标注页和服务清单可访问。

## 目录

```text
cmd/server/      启动入口
internal/domain/ 区域、人工记录、失效记录模型
internal/mock/   本地识别 mock 与图片版本
internal/scene/  Go 标准库原图生成
internal/store/  JSON 原子读写与版本归档
internal/service/识别合并、人工操作、版本失效
internal/server/ net/http API 与服务核验
internal/webui/  嵌入式标注页与服务清单页
data/            reviews / invalidations / runtime JSON
```
