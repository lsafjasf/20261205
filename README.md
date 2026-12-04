# 20261205

Repository initialized for 20261205.

## AI 失败任务复核队列

Go 1.24、仅标准库实现。汇总结构错误、工具失败、内容拦截、超时四类失败任务，
按风险与可恢复性分组，提供复核队列页与处置接口。

### 运行

```sh
go run ./cmd/reviewqueue   # 默认 :8080，可用 ADDR=:端口 覆盖
```

### 接口

- `GET /` 复核队列页（由 `Queue.Result()` 分组结果渲染）
- `GET /api/queue` 分组 JSON 结果
- `POST /api/notify` 上报失败通知（按类型校验；指纹去重，重复通知只累计次数）
- `POST /api/items/{id}/action` 处置：`retry` / `downgrade` / `close`，必须带 `reason`；
  `retry` 的原因须在 `config/retry_reasons.json` 允许列表内
- `POST /api/fixes/{id}/apply` 应用 `config/fix_configs.json` 中的修复配置，只重跑匹配的受影响任务
- `GET /api/items/{id}/suggestion` 恢复建议，来自本地 `mock/recovery_suggestions.json`

### 数据文件

- `config/retry_reasons.json` 允许的重试原因
- `config/fix_configs.json` 修复配置（按 `failure_type` + `match_field`/`match_value` 圈定受影响任务）
- `mock/recovery_suggestions.json` 本地 mock 的任务恢复建议
