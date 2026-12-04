# 架构说明：操作审计导出服务（uid4-0018）

## 1. 目标与约束

本服务面向“AI 应用操作审计”场景，把一次用户请求经过的四类事件——
**模型调用（model）、检索（retrieval）、工具（tool）、权限校验（permission）**——
按 `TraceID`（调用链）汇总成可导出、可核验、可增量、可按权限查看的审计回执。

硬性约束：

- Go 1.24 模块（`go.mod` 中 `go 1.24`），**只允许标准库**；
- 敏感字段必须脱敏，但同一敏感值在不同事件/链/版本间仍可关联；
- 异常关联样例来自**本地 mock**（进程内夹具 + 可选 `net/http` mock 服务）；
- 导出期间到达的新事件必须能形成增量版本，范围可核验；
- 删除请求只能移除白名单字段，拒绝越权字段且整单原子；
- 审计页是权限受控的回执页；增量范围与脱敏字段必须落 JSON 文件。

## 2. 分层

```
cmd/audit-export (main)
  ├─ serve   装配 configs + store + masker + ledger + exporter + deleter + RBAC + httpapi
  ├─ demo    确定性端到端编排（含 mock HTTP、水标钩子、删除场景、HTML 落盘、verify）
  ├─ mock    独立本地 mock HTTP 服务
  └─ verify 产物自检 CLI

internal/httpapi   net/http ServeMux（Go 1.22+ 方法路由）、RBAC 中间件、JSON/HTML 处理器
internal/page      embed templates/*.html，html/template 渲染回执页/总览页/错误页
internal/export    Creator：水标快照 → 范围解析 → 脱敏 → 链聚合 → bundle/manifest/receipt → ledger
internal/chain     按 TraceID 分组、四类计数、状态计数、异常信号规则、链内哈希关联、样例挂载
internal/mask      Policy、递归脱敏、HMAC-SHA256 关联哈希、展示掩码、MaskingReport
internal/policy    RBACConfig（角色→权限、令牌→角色）与 DeletionConfig（字段白名单）
internal/delete    删除编排：校验分区 → store 应用/拒绝台账 → 追加 permission 审计事件
internal/store     RWMutex 保护的事件日志；seq 单调；events.json/deletions.json 原子持久化
internal/mockdata  固定夹具（5 条链/21 事件）、3 条异常关联样例、MockServer、HTTPClient/LocalProvider
internal/verify    目录级断言：文件存在、版本一致、SHA256、脱敏记录、增量衔接
internal/audit     全部领域 DTO（Event/ChainSummary/ExportReceipt/Manifest/DeletionRecord…）
internal/atomicx   临时文件 + rename 的原子 JSON 写
```

依赖方向单向向下：`cmd → httpapi/demo → export/delete/page → chain/mask/policy/store/mockdata → audit/atomicx`。
`audit` 不依赖任何内部包；脱敏后的具体事件类型 `audit.MaskedEvent` 放在 `audit`，
`mask` 包以类型别名 `mask.MaskedEvent = audit.MaskedEvent` 对外暴露，避免环依赖，
同时保证 bundle 落盘再读回后模板拿到的是带 `time.Time` 的具体结构体而非 map。

## 3. 核心数据流

### 3.1 事件写入与水标

`Store` 持有 `[]audit.Event` 与 `sync.RWMutex`。`Append` 在写锁内分配
`Seq = max(seq)+1`（单调、无洞由单写者锁保证），补时间戳后整表原子写
`events.json`（`os.CreateTemp` + `MarshalIndent` + `Rename`）。`Seed` 按夹具顺序
分配 1..N，供 demo/首次启动复现。`Watermark()` 返回 `ThroughSeq/ThroughTS/Count`，
是导出的唯一边界依据；时间戳仅用于展示与辅助范围。

### 3.2 导出版本与增量协议

`Creator.Create` 的顺序刻意保证语义可证：

1. `wm := Store.Watermark()` —— **先快照**；
2. 调用 `Hooks.AfterWatermark(wm)`（demo 在此注入新链；生产无钩子）；
3. 解析范围：`full → afterSeq=0`；`incremental →` 由 `base_export_id` 或台账最新
   回执得到基准，`afterSeq = base.Range.ThroughSeq`；
4. 以**快照值** `throughSeq = wm.ThroughSeq` 读取 `EventsRange(afterSeq, throughSeq)`，
   快照后追加的事件不会进入本版本；
5. 脱敏 → `chain.Aggregate` → 拉取 mock 异常样例（`SampleProvider`）→ 生成
   `MaskingReport` 与 `ExportBundle`；
6. 版本号 `Ledger.NextVersion()`（max+1），写 `exports/export-v<n>/{bundle,manifest,
   receipt}.json`，计算 bundle 文件 SHA256，追加 `export_ledger.json`。

范围区间统一为左开右闭 `(AfterSeq, ThroughSeq]`。因此连续增量天然衔接：
`v2.AfterSeq == v1.ThroughSeq`，`verify` 与 HTTP 测试都断言该不变量。

### 3.3 脱敏与哈希关联

策略 `configs/masking_policy.json` 声明字段名、展示策略（redact / partial_email /
partial_phone / partial_query / partial_ip）与是否参与关联。`Masker.maskNode`
递归遍历 `map[string]any`/`[]any`，按键名大小写不敏感匹配（因此嵌套
`arguments.api_key` 也会被脱敏）。每个命中产出 `audit.MaskedValue`：

- `display`：不可逆的展示掩码（如 `l***@example.com`、`138****8000`、`203.0.*.*`）；
- `hash`：`"sha256:" + hex(HMAC-SHA256(salt, lower(field) + 0x00 + value))[:16]`。

把字段名纳入 HMAC 输入，使同值不同字段不会错误并组；盐来自 `AUDIT_MASK_SALT`，
否则用策略文件演示盐；manifest 只写 `salt_fingerprint = sha256(salt)[:12]`。
哈希确定性且与进程/版本无关，所以同一 `api_key` 在 v1 的 8 个事件与 v2 新链的
2 个事件中得到同一 hash，关联组跨版本闭合。`BuildReport` 汇总字段统计与
`CorrelationKey{hash, field, occurrences[]}`，链内另由 `CorrelationsForChain` 给出。

## 4. 异常关联与本地 mock

`internal/mockdata` 是唯一样例来源：

- `SeedEvents()`：17 条固定事件、4 条调用链（1001 正常问答；1002 权限拒绝→模型
  超时→检索 0 结果且慢→工具 500 的四类型联动故障；1003 慢检索触发模型重试；
  1004 提示注入被权限策略拦截、外发工具 403）。
- `IncrementalChain()`：`chain-req-1005` 4 条事件，复现导出期间到达，并复用
  同一 `api_key` 与 u-1001 邮箱/手机号以验证跨版本哈希关联。
- `AnomalySamples()`：3 条人工编排的关联样例（`ANOM-001/002/003`），含
  `linked_event_ids`、`signal_kinds`、叙述。
- `NewMockServer()`：标准库 `net/http` 提供 `/mock/anomaly-samples`、
  `/mock/events`、`/mock/chains/{traceID}`、`/healthz`；`HTTPClient` 实现
  `export.SampleProvider` 经 HTTP 拉取；`LocalProvider` 为进程内默认。

`chain.anomalySignals` 不依赖样例文本，而是从状态/标签/载荷确定性推导信号
（`permission_denied`、`model_timeout`、`retrieval_empty/slow`、`tool_failure/blocked`、
`prompt_injection` 等）；聚合结果把 mock 样例按 `TraceID` 挂到链上，页面同时呈现
“实时计算的信号 + 本地 mock 的关联样例”。demo 与 `serve --with-mock` 都真实
启动 mock HTTP 并走 HTTP 客户端取样例（服务日志可见每次导出的
`mock GET /mock/anomaly-samples`）。

## 5. 权限与回执页

- `configs/rbac.json` 定义角色权限与 Bearer 令牌；`RBAC.ResolveFromHeaders`
  先认 `Authorization: Bearer <token>`，再认演示用 `X-Audit-Role`；未知凭据得到
  无权限 principal。
- `requireAPI(perm, h)`：无凭据 → 401 JSON；有权限不足 → 403 JSON。
- `requirePage(perm, h)`：同样判定，但失败渲染 `page.RenderError` 的中文 HTML
  错误页（401/403/404/500）。
- 导出成功返回 `ExportReceipt`（含 `page_url=/receipts/<exportID>`）；
  `GET /receipts/{id}` 从台账取回执、从 `exports/<id>/bundle.json` 取 bundle，
  用嵌入模板渲染审计页：范围表、脱敏/哈希表、mock 异常样例、逐链卡片
  （类型计数、状态徽章、异常信号、哈希关联表、事件时间线与脱敏载荷）。
  `GET /audit` 渲染当前事件库的实时总览（含删除台账）。

## 6. 删除（字段级、白名单、可审计）

请求 `DeletionRequest{target:{type:event|chain|subject,id}, fields[], reason}`：

1. `DeletionConfig.ValidateFields` 把字段分为 allowed/rejected（去重排序）；
2. 若有 rejected 或无有效字段：`Store.RecordRejected` 写 `deletions.json`，
   `delete.Service` 追加一条 `kind=permission, status=denied` 的审计事件
   （`action=audit:field_deletion`，含拒绝字段数），返回 `FieldsRejectedError`
   → HTTP 400，**不触碰任何事件**；
3. 全部命中白名单：`Store.ApplyDeletion` 在同一写锁内解析目标集合
   （event/chain/subject），按点路径删除：`actor.email/phone` 置空，
   `payload.<dotted key>` 递归删 map key；统计每路径出现次数与受影响事件数，
   原子重写 `events.json` 与 `deletions.json`；随后追加 `permission=ok` 事件。

受保护/不可删字段（`seq/event_id/trace_id/kind/ts`、`actor.user_id/role`、
`payload.api_key/token/secret`）不在白名单，尝试即拒绝。删除只改当前事件库；
历史导出 bundle/receipt 是时点快照，保持不变，构成“回执不可篡改、当前库可擦除”
的平衡。

## 7. 持久化与并发

- 所有 JSON 写均经 `atomicx.WriteJSON`：同目录临时文件 → 写 + `chmod 0644` →
  `rename`，避免半写文件；读取用 `ReadJSON`。
- `Store` 一把 `RWMutex` 覆盖事件与删除台账；`Ledger` 独立互斥；`Creator` 无
  可变共享状态（除注入的 `Hooks`，demo 单线程使用）。`go test -race ./internal/...`
  通过；HTTP 处理器可并发调用导出/写入。
- 数据目录可由 `--data-dir`/`DATA_DIR` 指定；`demo` 使用独立的 `artifacts/audit`
  并在开始时重置，保证产物可重复生成；`serve` 持久化并在重启后加载。

## 8. 验证策略

- 单元/集成测试（`go test ./...`）：mask 哈希与策略、store 范围/删除/重载、
  chain 信号与关联、RBAC/白名单、export v1→v2 与钩子注入、删除后 v3 与 v1
  快照对比、HTTP 全权限矩阵与 HTML 渲染、mock HTTP 客户端。
- `internal/verify` 对任意数据目录做 20+ 断言并被 `demo` 末尾调用、也提供
  `audit-export verify` CLI；退出码非 0 可接入 CI。
- 手工走查见 README 的 curl 段落；本次已用真实进程验证 401/403/200/201/400
  与页面 200 渲染（磁盘 bundle 往返路径）。

## 9. 扩展点

- 新增敏感字段：改 `configs/masking_policy.json`（名称 + 策略），无需改代码；
  自定义展示可在 `mask.DisplayValue` 增加策略分支。
- 新增事件类型：扩展 `audit.Kind` 与 `AllKinds()`，在 `chain.anomalySignals`
  增加规则，页面 `kindCN` 增加中文名。
- 鉴权对接真实 IdP：替换 `RBAC.ResolveFromHeaders` 的令牌映射即可，中间件与
  处理器不依赖具体认证方式。
- 导出目标：`Creator` 目前写本地 JSON；可在 `Create` 后把 bundle 上传对象存储，
  回执 `Files`/`BundleSHA256` 已为外部校验预留。
