package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ExtractItems 从原始结果中提取带稳定 Key 的条目。
// 表格行用行 id、树节点用路径、日志行用 index 作为 Key，
// 新增回包合并后已有条目的 Key 不变，注释因此保留。
func ExtractItems(r *ToolResult) ([]Item, error) {
	switch r.Type {
	case TypeTable:
		var p TablePayload
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			return nil, err
		}
		items := make([]Item, 0, len(p.Rows))
		for i, row := range p.Rows {
			key := fmt.Sprintf("row-%d", i)
			label := fmt.Sprintf("row %d", i)
			if id, ok := row["id"]; ok {
				key = fmt.Sprintf("row-%v", id)
				label = fmt.Sprintf("%v", row["host"])
			}
			data, _ := json.Marshal(row)
			items = append(items, Item{Key: key, Label: label, Data: data})
		}
		return items, nil
	case TypeTree:
		var p TreePayload
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			return nil, err
		}
		var items []Item
		var walk func(n *TreeNode)
		walk = func(n *TreeNode) {
			data, _ := json.Marshal(n)
			items = append(items, Item{Key: "node-" + n.Path, Label: n.Path, Data: data})
			for _, c := range n.Children {
				walk(c)
			}
		}
		if p.Root != nil {
			walk(p.Root)
		}
		return items, nil
	case TypeLog:
		var p LogPayload
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			return nil, err
		}
		items := make([]Item, 0, len(p.Lines))
		for _, l := range p.Lines {
			data, _ := json.Marshal(l)
			items = append(items, Item{
				Key:   fmt.Sprintf("line-%d", l.Index),
				Label: fmt.Sprintf("#%d %s", l.Index, l.Msg),
				Level: l.Level,
				Data:  data,
			})
		}
		return items, nil
	}
	return nil, fmt.Errorf("unknown result type %q", r.Type)
}

// ApplyView 将派生视图的筛选与标记应用到条目上。
// 只读取原始结果，绝不修改；返回的 Hidden 标记供前端折叠显示。
func ApplyView(r *ToolResult, v *DerivedView) ([]Item, error) {
	items, err := ExtractItems(r)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(v.Filter.Query))
	for i := range items {
		it := &items[i]
		if m, ok := v.Marks[it.Key]; ok {
			mCopy := m
			it.Mark = &mCopy
		}
		hidden := false
		if q != "" && !strings.Contains(strings.ToLower(string(it.Data)), q) {
			hidden = true
		}
		if v.Filter.Level != "" && it.Level != "" && it.Level != v.Filter.Level {
			hidden = true
		}
		if v.Filter.FlaggedOnly && (it.Mark == nil || !it.Mark.Flagged) {
			hidden = true
		}
		it.Hidden = hidden
	}
	return items, nil
}
