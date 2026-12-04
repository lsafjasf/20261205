# 20261205

可访问 AI 输出页面演示项目。仅使用 Go 1.24 标准库（`net/http`、`embed`、
`encoding/json`、`sync`），无第三方依赖。

## 运行

```bash
go run .
# 打开 http://localhost:8080
```

可选参数：`-addr` 监听地址、`-data` mock 数据目录、`-archive` 归档目录。

## 无障碍能力与实现位置

- 屏幕阅读器：语义化地标（`header/nav/main/footer`）、`role="log"` 直播区域、
  工具失败使用 `role="alert"`，引用、表格、工具状态均有可读文本。
- 键盘导航：跳转链接（skip link）、原生 `button/table/dl/ol` 元素、
  可见焦点样式（`:focus-visible`）与逻辑 Tab 顺序。
- 高对比模式：`web/styles.css` 中 CSS 变量切换黑白高对比配色，
  并通过 `@media (forced-colors: active)` 适配系统强制颜色；选择持久化在
  `localStorage`，首次访问会跟随系统设置。
- 不重复朗读：每个 SSE 事件带唯一 ID，服务端依据 `Last-Event-ID` 续传跳过，
  客户端 `seenEventIds` 再去重；流式文本只追加不重绘，播报以段落汇总代替逐字。
- 失败与等待区分：连接状态 `waiting/connected/error` 三态分离，
  工具状态 `waiting/running/completed/failed` 使用不同颜色、文本与 ARIA 角色。
- 结构化输出：表格使用 `table/caption/th(scope)/td`，术语使用 `dl/dt/dd`，
  均为原生语义标签。

## 本地 mock 与归档

- 引用与错误提示文本来自 `data/citations.json`、`data/errors.json`，
  由 `/api/citations`、`/api/errors` 供给，不访问外部服务。
- 流式更新归档到 `archives/stream-events.json`，
  工具状态归档到 `archives/tool-statuses.json`；
  写入使用互斥锁 + 临时文件原子替换，按事件 ID 去重，可通过
  `/api/archive/stream`、`/api/archive/tools` 读取。

## 测试

```bash
go test ./...
```

覆盖 mock 加载、归档去重与持久化、SSE 事件帧与 `Last-Event-ID` 续传。
