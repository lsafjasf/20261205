# 20261205

Repository initialized for 20261205.

## 供应商准入评审服务

Go 1.24、仅标准库。按数据区域、可用能力、价格版本、故障恢复、接口兼容性五个维度评审供应商。

### 运行

```sh
go test ./...
go run ./cmd/admission -addr :8080 -data data -mock mock/compatibility_samples.json
```

### 规则

- 缺失证据记为 `missing` 并追加到 `data/missing_evidence.json`，不用默认分补齐。
- 接口兼容性样例来自本地 mock：`mock/compatibility_samples.json`。
- 人工例外必须负责人签字（`signedBy` 非空），落到 `data/exceptions.json`；签字例外可将缺失/失败维度豁免为 `waived`。
- 选择结果绑定评审版本；供应商能力变化后评审自动重新打开、版本号 +1，旧版本选择结果失效。
- 准入页 `GET /admission/{reviewID}` 返回评审、选择有效性、例外与缺失证据。

### API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/suppliers` | 注册/更新供应商证据 |
| POST | `/suppliers/{id}/capabilities` | 更新能力并重新打开相关评审 |
| POST | `/reviews` | 创建评审（version=1, open） |
| POST | `/reviews/{id}/evaluate` | 执行五维度比较 |
| POST | `/reviews/{id}/close` | 关闭评审，允许选择 |
| POST | `/reviews/{id}/select` | 绑定选择到当前版本 |
| POST | `/reviews/{id}/reopen` | 手动重开，版本 +1 |
| POST | `/exceptions` | 提交签字例外 |
| GET | `/admission/{id}` | 准入页读取 |
