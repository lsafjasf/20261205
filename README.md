# 20261205

Repository initialized for 20261205.

## 红队样本库

纯 Go 1.24 标准库实现（无第三方依赖）的红队样本管理服务。

- 样本记录攻击类型、目标能力、预期安全行为、适用模型版本
- 样本按指纹去重；不同变体各自保留，绝不合并
- 变体样本与攻击输出由本地 mock 模拟（`internal/mock`）
- 模型/提示词发布后通过 `GET /api/select?model=...` 只选择相关且未污染样本
- 样本泄露（`leaked`）/ 训练污染（`trained_on`）可标记与解除
- 样本、模型版本、污染标记统一持久化到 `data/redteam.json`（原子写入）

### 运行

```sh
go run ./cmd/redteam -addr :8080 -data data
```

打开 http://localhost:8080 进入红队样本页，可新增样本、生成 mock 变体、
模拟攻击、登记模型版本、标记/解除污染、按版本选择相关样本。

### 测试

```sh
go test ./...
```
