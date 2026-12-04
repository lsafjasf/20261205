# 并发段落合并与语义冲突标记

两名用户同时修改同一份 AI 生成内容时，编辑器按**段落**做三路合并、标出语义冲突，并把
合并结果与逐段回退落到 JSON 文件。全部能力仅使用 Go 1.24 标准库（`sync`、`context`、
`net/http`、`encoding/json`、`crypto` 等），无第三方依赖。

## 需求映射

- 按段落合并：以段落 ID 为合并单元，做 base / 编辑者 A / 编辑者 B 三路合并
  （`internal/merge`）。
- 语义冲突标记：双方同改一段且结果不同时，用 token + bigram 的 Jaccard 相似度打分，
  标记 `semantic_conflict` / `delete_conflict`（`internal/merge/similarity.go`）。
- 并发处理：段落合并走有界 goroutine 池（`sync.WaitGroup`），来源页读取每 ID 一个
  goroutine 并发拉取（`internal/source`）。
- 本地 mock 草案：两名编辑者的草案来自 `content.MockEditorADraft` /
  `content.MockEditorBDraft`，不访问远程服务。
- 接受一侧不覆盖另一侧引用：裁决只换文本，引用取双方并集去重，双侧来源都保留
  （`merge.ResolveConflict`）。
- 来源页通过接口读取：`source.Provider` 接口，提供本地 mock 与基于 `net/http` 的
  HTTP 实现（后者由 `httptest` 覆盖测试）。
- 记录合并负责人：每个版本与每次回退都持久化 `owner`，裁决段落记录 `resolved_by`。
- 新版本与逐段回退落 JSON：`internal/version` 以临时文件 + 原子 rename 写入
  `versions/`、`rollbacks/` 和 `latest.json`；回退只替换目标段落并生成新版本。

## 目录结构

```
cmd/mergetool/          端到端演示入口
internal/content/       段落/引用/草案模型与本地 mock
internal/source/        来源页 Provider 接口、mock 与 HTTP 实现
internal/merge/         并发三路合并、语义冲突、冲突裁决
internal/version/       JSON 文件版本存储与逐段回退
```

## 运行

```bash
go run ./cmd/mergetool --data data --owner zhang.wei
```

输出目录示例：

```
data/
├── latest.json                 # 当前最新版本指针
├── versions/
│   ├── ver-xxxx.json           # 自动合并中间版（含待裁决冲突）
│   ├── ver-yyyy.json           # 裁决后的正式合并版
│   └── ver-zzzz.json           # 逐段回退产生的新版本
└── rollbacks/
    └── rb-xxxx.json            # 回退审计记录（负责人、段落、原因）
```

## 测试

```bash
go test -race -count=1 ./...
```

覆盖：合并状态判定、语义冲突与删除冲突、裁决保留双侧引用、引用并集去重、
mock/HTTP 来源页并发读取、版本保存加载、逐段回退只影响目标段落。
