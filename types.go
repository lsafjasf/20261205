package main

import (
	"encoding/json"
	"time"
)

// ResultType 是工具返回结果的类型。
type ResultType string

const (
	TypeTable ResultType = "table"
	TypeTree  ResultType = "tree"
	TypeLog   ResultType = "log"
)

// ToolResult 是工具的一次返回结果。Payload 为原始 JSON，
// 派生视图永远不会修改它；新增回包通过 merge 追加条目。
type ToolResult struct {
	ID             string          `json:"id"`
	Type           ResultType      `json:"type"`
	Title          string          `json:"title"`
	CreatedAt      time.Time       `json:"createdAt"`
	Payload        json.RawMessage `json:"payload"`
	Interpretation string          `json:"interpretation,omitempty"`
	MergeCount     int             `json:"mergeCount"`
}

// Mark 是用户在派生视图中对单个条目的人工注释。
type Mark struct {
	Flagged   bool      `json:"flagged"`
	Note      string    `json:"note,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Filter 是派生视图的筛选配置，仅作用于派生视图。
type Filter struct {
	Query       string `json:"query,omitempty"`
	FlaggedOnly bool   `json:"flaggedOnly,omitempty"`
	Level       string `json:"level,omitempty"` // 仅日志类型使用
}

// DerivedView 派生视图：只保存筛选与标记，不保存也不修改原始结果。
type DerivedView struct {
	ID        string          `json:"id"`
	ResultID  string          `json:"resultId"`
	Name      string          `json:"name"`
	Filter    Filter          `json:"filter"`
	Marks     map[string]Mark `json:"marks"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// Item 是从原始结果中提取的条目，Key 在合并新增回包后保持稳定，
// 因此人工注释可以跨合并保留。
type Item struct {
	Key    string          `json:"key"`
	Label  string          `json:"label"`
	Level  string          `json:"level,omitempty"`
	Data   json.RawMessage `json:"data"`
	Mark   *Mark           `json:"mark,omitempty"`
	Hidden bool            `json:"hidden,omitempty"`
}
