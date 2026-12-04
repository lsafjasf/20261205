// Package stream 定义 AI 输出的脚本化事件序列以及 SSE 推送逻辑。
// 每个事件都带有全局唯一 ID，客户端可通过 Last-Event-ID 续传，
// 服务端与客户端共同保证同一事件不会被重复朗读或重复归档。
package stream

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"a11yai/internal/archive"
	"a11yai/internal/mock"
)

// Event 是推送给浏览器的一条 SSE 事件，Data 会原样作为 JSON 负载发送。
type Event struct {
	ID   string
	Name string
	Data map[string]any
}

// Script 构造一段确定性的演示事件序列，覆盖流式文本、工具状态、
// 结构化输出（表格与定义列表）以及失败/等待两种需区分的状态。
func Script(store *mock.Store) []Event {
	events := []Event{
		{ID: "evt-1", Name: "stream", Data: map[string]any{
			"text": "以下是关于可访问性的要点汇总，所有内容都可被屏幕阅读器读取。",
		}},
		{ID: "evt-2", Name: "tool_status", Data: map[string]any{
			"toolId": "search", "toolName": "资料检索", "status": "waiting",
			"label": store.Waiting.Label, "message": store.Waiting.Message,
		}},
		{ID: "evt-3", Name: "tool_status", Data: map[string]any{
			"toolId": "search", "toolName": "资料检索", "status": "running",
			"label": "运行中", "message": "正在检索可访问性标准文档。",
		}},
		{ID: "evt-4", Name: "stream", Data: map[string]any{
			"text": "首先，动态内容必须通过 ARIA 直播区域告知辅助技术。",
		}},
		{ID: "evt-5", Name: "tool_status", Data: map[string]any{
			"toolId": "search", "toolName": "资料检索", "status": "completed",
			"label": "已完成", "message": "检索到 3 条可信来源。",
		}},
		{ID: "evt-6", Name: "structured", Data: map[string]any{
			"semantic": "table",
			"caption":  "可访问性能力对照表",
			"headings": []string{"能力", "实现方式", "参考来源"},
			"rows": [][]string{
				{"屏幕阅读器", "ARIA 直播区域与语义化标签", "WCAG 2.2"},
				{"键盘导航", "可见焦点与逻辑 Tab 顺序", "WAI-ARIA APG"},
				{"高对比模式", "CSS 变量与 forced-colors 适配", "WCAG 2.2"},
			},
		}},
		{ID: "evt-7", Name: "tool_status", Data: map[string]any{
			"toolId": "calculator", "toolName": "数据计算", "status": "waiting",
			"label": store.Waiting.Label, "message": store.Waiting.Message,
		}},
		{ID: "evt-8", Name: "tool_status", Data: map[string]any{
			"toolId": "calculator", "toolName": "数据计算", "status": "failed",
			"label":   store.Errors["tool_timeout"].Label,
			"message": store.Errors["tool_timeout"].Message,
			"hint":    store.Errors["tool_timeout"].Hint,
		}},
		{ID: "evt-9", Name: "structured", Data: map[string]any{
			"semantic": "dl",
			"caption":  "术语解释",
			"terms": []map[string]string{
				{"term": "直播区域", "desc": "页面动态变化时自动通知屏幕阅读器的区域。"},
				{"term": "高对比模式", "desc": "提高前景与背景对比度，便于低视力用户阅读。"},
			},
		}},
		{ID: "evt-10", Name: "citations", Data: map[string]any{
			"citations": store.Citations,
		}},
		{ID: "evt-11", Name: "stream", Data: map[string]any{
			"text": "以上内容均已通过本地 mock 数据生成，可使用 Tab 键在各区域间移动。",
		}},
		{ID: "evt-12", Name: "done", Data: map[string]any{
			"message": "输出完成",
		}},
	}
	return events
}

// Serve 通过 SSE 推送事件。支持 Last-Event-ID 续传：已发送过的事件
// 会被跳过，因此重连后不会重复朗读，也不会重复归档。
func Serve(w http.ResponseWriter, r *http.Request, events []Event, streamArc, toolArc *archive.Archiver) error {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("当前响应构造器不支持流式推送")
	}

	resumeFrom := eventNumber(r.Header.Get("Last-Event-ID"))
	now := time.Now().UTC().Format(time.RFC3339)

	for _, event := range events {
		if eventNumber(event.ID) <= resumeFrom {
			continue
		}

		payload, err := encodeData(event.Data)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "id: %s\nevent: %s\ndata: %s\n\n", event.ID, event.Name, payload)
		flusher.Flush()

		archiveEvent(event, now, streamArc, toolArc)

		select {
		case <-r.Context().Done():
			return r.Context().Err()
		case <-time.After(450 * time.Millisecond):
		}
	}
	return nil
}

func archiveEvent(event Event, now string, streamArc, toolArc *archive.Archiver) {
	record := archive.Event{ID: event.ID, Kind: event.Name, CreatedAt: now}
	switch event.Name {
	case "tool_status":
		record.Status, _ = event.Data["status"].(string)
		record.Text, _ = event.Data["message"].(string)
		_, _ = toolArc.Add(record)
	case "stream":
		record.Text, _ = event.Data["text"].(string)
		_, _ = streamArc.Add(record)
	default:
		record.Text, _ = event.Data["message"].(string)
		_, _ = streamArc.Add(record)
	}
}

func eventNumber(id string) int {
	id = strings.TrimPrefix(id, "evt-")
	n, err := strconv.Atoi(id)
	if err != nil {
		return 0
	}
	return n
}

func encodeData(data map[string]any) (string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(raw), "\n", " "), nil
}
