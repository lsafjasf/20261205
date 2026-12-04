# 20261205

Repository initialized for 20261205.

## 首次使用授权流程（consentflow）

一个仅依赖 **Go 1.24 标准库** 的示例服务，演示功能首次进入时的逐项授权流程。
所有能力示例均为本地确定性 mock，不发起任何网络请求，也不读取真实个人数据。

### 需求与实现对照

- 首次进入说明可访问数据、模型能力、不可逆动作：`internal/catalog` 把授权对象分为
  `data` / `model` / `action` 三类，动作类强制标记 `Irreversible`，由
  `internal/service/explain.go` 汇总成说明页（HTML 与 Markdown 均可生成）。
- 逐项授权或稍后设置：`POST /api/authorizations/{id}/grant|revoke` 逐项写入真实决定；
  教程接口提供 `defer`（稍后设置），延迟决定不附带任何授权。
- 授权对象交给 Go 1.24 标准库：JSON 持久化基于 `encoding/json`（含 1.24 的 `omitzero`），
  数据目录通过 1.24 新增的 `os.Root` 限定访问边界；另使用 `iter` 序列、`testing.T.Context`、
  `slices`/`maps` 等标准库能力，模块声明为 `go 1.24`，无第三方依赖。
- 权限变化立即影响新请求：门控只有一个检查点 `Service.checkGranted`，每次调用实时读取
  `consent.Store`，不缓存授权结果；授予/撤销在下一次请求立即生效（有测试与 HTTP 演示）。
- 教程完成与真实授权分开保存：真实授权只写 `authorizations.json`，教程阅读状态只写
  `tutorial-state.json`；两个包互不引用对方文件，测试断言任何一方都不会创建对方的文件。
- 阅读教程不等于同意：完成教程后调用能力仍返回 `403`，拒绝信息显式标注
  `tutorial completed, but reading it is not consent`。
- 能力示例用本地 mock：`internal/mock` 内置虚构通讯录/笔记/天气数据、确定性规则模型
  （摘要、情感、趋势）以及受限工作目录内的导出/清空动作。

### 目录结构

- `internal/catalog`：功能与授权对象注册表及校验。
- `internal/jsonfs`：基于 `os.Root` 的受限 JSON 存储助手（原子替换、路径越界拦截）。
- `internal/consent`：真实授权存储（`authorizations.json`）。
- `internal/tutorial`：教程阅读状态存储（`tutorial-state.json`）。
- `internal/mock`：本地 mock 数据、模型与不可逆动作。
- `internal/service`：实时门控、说明页构建（HTML/Markdown）与 HTTP 接口。
- `cmd/consentflow`：CLI 入口，含 `serve`、`page`、`demo` 三个子命令。

### 快速开始

```bash
# 端到端行为演示（无需起服务，自动走完拒绝→读教程仍拒绝→逐项授权→撤销生效）
go run ./cmd/consentflow demo --data ./data --workdir ./data/work

# 生成本地说明页（HTML 或 Markdown）
go run ./cmd/consentflow page --feature insight-briefing --format html --out page.html
go run ./cmd/consentflow page --feature weather-lens --format markdown

# 启动本地 HTTP 服务
go run ./cmd/consentflow serve --addr 127.0.0.1:8080 --data ./data --workdir ./data/work
```

### 主要 HTTP 接口

- `GET  /api/features`：列出功能及其授权对象。
- `GET  /api/features/{id}/explanation`：说明页数据（授权状态与教程状态分列）。
- `GET  /api/features/{id}/explanation/page?format=html|markdown`：生成说明页。
- `POST /api/features/{id}/tutorial/view|complete|defer`：只写教程状态文件。
- `POST /api/authorizations/{targetId}/grant|revoke`：只写授权文件，立即生效。
- `POST /api/invoke/{targetId}`：按对象类型调用 mock 数据/模型/动作，未授权返回 403。

### 测试

```bash
go test -race -count=1 ./...
```

测试覆盖：教程完成不授权、撤销对下一请求立即生效、逐项授权互不串扰、两个 JSON 文件
严格分离、存储路径越界拦截、mock 确定性以及完整 HTTP 授权流程。
