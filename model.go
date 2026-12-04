package main

import (
	"encoding/json"
	"fmt"
)

// MockModel 是本地 mock 模型，代替真实模型完成
// "结果解释" 与 "新增回包"，完全离线、确定性输出。
type MockModel struct{}

// Interpret 生成对结果的解释文本（mock）。
func (MockModel) Interpret(r *ToolResult) string {
	items, err := ExtractItems(r)
	if err != nil {
		return fmt.Sprintf("[mock] 无法解析结果: %v", err)
	}
	switch r.Type {
	case TypeTable:
		warn, crit := 0, 0
		for _, it := range items {
			var row map[string]any
			if json.Unmarshal(it.Data, &row) == nil {
				switch row["status"] {
				case "warn":
					warn++
				case "crit":
					crit++
				}
			}
		}
		return fmt.Sprintf("[mock] 表格共 %d 行：%d 行 warn，%d 行 crit，其余正常。建议优先处理 crit 主机。",
			len(items), warn, crit)
	case TypeTree:
		return fmt.Sprintf("[mock] 目录树共 %d 个节点。深层节点建议关注 /var/log 下的日志体积增长。", len(items))
	case TypeLog:
		levels := map[string]int{}
		for _, it := range items {
			levels[it.Level]++
		}
		return fmt.Sprintf("[mock] 日志共 %d 行：ERROR=%d，WARN=%d，INFO=%d，DEBUG=%d。建议先排查 ERROR。",
			len(items), levels["ERROR"], levels["WARN"], levels["INFO"], levels["DEBUG"])
	}
	return "[mock] 未知类型"
}

// Extend 生成 "新增回包"（mock）：为结果追加一批新条目。
// 合并只追加新 Key 的条目，不修改、不删除已有条目，
// 因此派生视图中的人工注释不会被覆盖。
func (MockModel) Extend(r *ToolResult) (*ToolResult, error) {
	switch r.Type {
	case TypeTable:
		var p TablePayload
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			return nil, err
		}
		maxID := 0
		for _, row := range p.Rows {
			if id, ok := row["id"].(float64); ok && int(id) > maxID {
				maxID = int(id)
			}
		}
		extra := genTable(maxID+1, 3)
		p.Rows = append(p.Rows, extra.Rows...)
		return marshalPayload(r, &p)
	case TypeTree:
		var p TreePayload
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			return nil, err
		}
		n := r.MergeCount + 1
		p.Root.Children = append(p.Root.Children, &TreeNode{
			Name: fmt.Sprintf("mnt%d", n),
			Path: fmt.Sprintf("/mnt%d", n),
			Children: []*TreeNode{
				{Name: "data.img", Path: fmt.Sprintf("/mnt%d/data.img", n), Size: 1048576 * n},
			},
		})
		return marshalPayload(r, &p)
	case TypeLog:
		var p LogPayload
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			return nil, err
		}
		maxIdx := 0
		for _, l := range p.Lines {
			if l.Index > maxIdx {
				maxIdx = l.Index
			}
		}
		extra := genLogs(maxIdx+1, 4)
		p.Lines = append(p.Lines, extra.Lines...)
		return marshalPayload(r, &p)
	}
	return nil, fmt.Errorf("unknown result type %q", r.Type)
}

func marshalPayload(r *ToolResult, p any) (*ToolResult, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	r.Payload = data
	r.MergeCount++
	return r, nil
}
