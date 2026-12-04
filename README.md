# 会议语音转写校对服务（Go 1.24 标准库）

本地 mock 驱动的会议转写与校对后端。转写候选和说话人判断全部由本地 mock
产出，不依赖任何外部 ASR / 声纹服务；仅使用 Go 1.24 标准库（`go.mod` 声明
`go 1.24`，无第三方依赖）。

## 需求与实现对应

- 时间段对齐：`internal/pipeline` 按词级时间戳（毫秒）对齐，片段输出
  `start_ms/end_ms` 与 `start_clock/end_clock`（`HH:MM:SS.mmm`）。
- 说话人 / 置信度 / 待确认词：每个词带 `confidence`，低于
  `domain.WordConfidenceFloor(0.75)` 标记 `pending=true`；片段展示自动说话人、
  候选说话人及归属置信度。
- 增量重算：编辑一句后 `service.EditSegment` 只调用
  `summary.RebuildFor` 重算关联摘要和引用，未关联条目进入 `unchanged`，
  并写入 `recompute_log`。
- 低置信不静默合并：含待确认词或说话人冲突的片段永远不参与相邻同说话人合并
  （`pipeline.canMerge`），保留独立片段与来源 `source_turns`。
- 说话人冲突人工确认：候选最高分低于 0.70 或前两名分差小于 0.15 判为冲突，
  片段状态置为 `speaker_conflict`，必须通过人工归属接口裁决。
- 保留原说话人标记：人工归属写入 `manual_speaker`，自动判断仍保留在
  `speaker_id` 与 `original_speaker`，候选列表不删除，另用 `resolved=true`
  标记冲突已解决。
- JSON 落盘：低置信词（`pending`）、人工归属（`manual*`、`manual_note`）
  均随会议整体以原子写入方式保存到 `data/<meeting-id>/meeting.json`。
- 校对页由接口完成：只提供 REST JSON 接口，不内置任何前端页面。
- 本地 mock：`internal/mockdata` 内置 6 个转写轮次与 6 组说话人候选，
  覆盖干净合并、低置信词、说话人冲突三种场景。

## 目录结构

- `cmd/server`：HTTP 服务入口，启动时自动 bootstrap mock 会议。
- `internal/domain`：核心领域模型与阈值常量。
- `internal/mockdata`：本地 mock ASR 转写候选与说话人判断候选。
- `internal/pipeline`：对齐、待确认词标记、冲突判定与合并隔离。
- `internal/summary`：摘要与引用构建、按片段增量重算。
- `internal/store`：会议 JSON 文件持久化（临时文件 + rename 原子写）。
- `internal/service`：校对用例编排（编辑、确认词、人工归属、重算日志）。
- `internal/api`：标准库 `net/http`（Go 1.22+ 方法路由）实现的校对接口。

## 运行与测试

```bash
go test ./...
go run ./cmd/server -addr :8080 -data-dir data -meeting-id demo
```

服务启动后可直接访问接口（默认已 bootstrap `demo` 会议）：

```bash
curl -s http://127.0.0.1:8080/api/meetings/demo/segments
```

## 校对接口

- `GET  /api/meetings/{id}`：完整会议（片段、摘要、重算日志、说话人表）。
- `POST /api/meetings/{id}/bootstrap`：从本地 mock 构建会议（已存在则原样返回）。
- `GET  /api/meetings/{id}/segments`：按时间段对齐的片段列表。
- `GET  /api/meetings/{id}/segments/{segmentID}`：单个片段（含逐词置信度）。
- `PUT  /api/meetings/{id}/segments/{segmentID}/text`：编辑句子，仅重算关联摘要与引用。
- `PUT  /api/meetings/{id}/segments/{segmentID}/words/{wordIndex}`：确认/修正待确认词。
- `PUT  /api/meetings/{id}/segments/{segmentID}/speaker`：人工裁决说话人冲突，保留原标记。
- `GET  /api/meetings/{id}/summary`：摘要及引用（引用含片段 ID、说话人、时间段、原文）。
- `GET  /api/meetings/{id}/recompute-log`：增量重算审计日志。
- `GET  /api/speakers`：说话人注册表。

请求示例：

```bash
# 编辑句子：响应中的 recompute 展示仅 SUM-SEG4 被重算
curl -X PUT http://127.0.0.1:8080/api/meetings/demo/segments/SEG4/text \
  -H 'Content-Type: application/json' \
  -d '{"text":"我补充一下，测试覆盖率已经达标，风险可控。"}'

# 确认低置信词（可同时给出修正文本）
curl -X PUT http://127.0.0.1:8080/api/meetings/demo/segments/SEG2/words/2 \
  -H 'Content-Type: application/json' -d '{"corrected_text":"预算"}'

# 人工裁决说话人冲突
curl -X PUT http://127.0.0.1:8080/api/meetings/demo/segments/SEG3/speaker \
  -H 'Content-Type: application/json' \
  -d '{"speaker_id":"S2","note":"人工核对音色确认"}'
```

## 片段状态

- `ok`：自动结果可信，无待确认词、无未解决冲突。
- `low_confidence`：含待确认词，片段保持独立、禁止合并。
- `speaker_conflict`：说话人候选冲突，需人工裁决。
- `low_confidence_and_conflict`：同时存在以上两种情况。
