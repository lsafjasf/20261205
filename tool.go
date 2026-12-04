package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// TablePayload 表格型工具返回。
type TablePayload struct {
	Columns []string         `json:"columns"`
	Rows    []map[string]any `json:"rows"`
}

// TreeNode 树型工具返回节点。
type TreeNode struct {
	Name     string      `json:"name"`
	Path     string      `json:"path"`
	Size     int         `json:"size,omitempty"`
	Children []*TreeNode `json:"children,omitempty"`
}

// TreePayload 树型工具返回。
type TreePayload struct {
	Root *TreeNode `json:"root"`
}

// LogLine 日志行。
type LogLine struct {
	Index  int    `json:"index"`
	Ts     string `json:"ts"`
	Level  string `json:"level"`
	Source string `json:"source"`
	Msg    string `json:"msg"`
}

// LogPayload 日志型工具返回。
type LogPayload struct {
	Lines []LogLine `json:"lines"`
}

// RunTool 是本地 mock 工具：在 Go 标准库中执行，按类型返回
// 表格、树或日志结果。不依赖任何真实模型或外部服务。
func RunTool(t ResultType) (*ToolResult, error) {
	r := &ToolResult{
		ID:        newID("res"),
		Type:      t,
		CreatedAt: time.Now(),
	}
	var payload any
	switch t {
	case TypeTable:
		r.Title = "主机监控表格"
		payload = genTable(1, 8)
	case TypeTree:
		r.Title = "目录扫描树"
		payload = genTree()
	case TypeLog:
		r.Title = "服务运行日志"
		payload = genLogs(1, 12)
	default:
		return nil, fmt.Errorf("unknown result type %q", t)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	r.Payload = data
	return r, nil
}

var hosts = []string{"web-01", "web-02", "db-01", "db-02", "cache-01", "mq-01", "api-01", "api-02"}

func genTable(startID, count int) *TablePayload {
	p := &TablePayload{Columns: []string{"id", "host", "cpu", "mem", "status"}}
	for i := 0; i < count; i++ {
		id := startID + i
		status := "ok"
		if id%5 == 0 {
			status = "warn"
		}
		if id%7 == 0 {
			status = "crit"
		}
		p.Rows = append(p.Rows, map[string]any{
			"id":     id,
			"host":   hosts[(id-1)%len(hosts)],
			"cpu":    10 + (id*37)%85,
			"mem":    20 + (id*53)%70,
			"status": status,
		})
	}
	return p
}

func genTree() *TreePayload {
	mk := func(name, path string, size int, children ...*TreeNode) *TreeNode {
		return &TreeNode{Name: name, Path: path, Size: size, Children: children}
	}
	leaf := func(name, path string, size int) *TreeNode { return mk(name, path, size) }
	root := mk("/", "/", 0,
		mk("etc", "/etc", 0,
			leaf("hosts", "/etc/hosts", 220),
			leaf("resolv.conf", "/etc/resolv.conf", 92),
			mk("nginx", "/etc/nginx", 0,
				leaf("nginx.conf", "/etc/nginx/nginx.conf", 2048),
			),
		),
		mk("var", "/var", 0,
			mk("log", "/var/log", 0,
				leaf("syslog", "/var/log/syslog", 102400),
				leaf("auth.log", "/var/log/auth.log", 4096),
			),
		),
		mk("home", "/home", 0,
			mk("deploy", "/home/deploy", 0,
				leaf("app.bin", "/home/deploy/app.bin", 8388608),
			),
		),
	)
	return &TreePayload{Root: root}
}

var logLevels = []string{"DEBUG", "INFO", "INFO", "WARN", "ERROR"}
var logSources = []string{"api", "worker", "scheduler", "auth"}
var logMsgs = []string{
	"request handled",
	"connection reset by peer",
	"job completed",
	"slow query detected",
	"token refreshed",
	"disk usage above threshold",
	"cache miss",
	"retrying upstream",
}

func genLogs(startIndex, count int) *LogPayload {
	p := &LogPayload{}
	base := time.Now().Add(-time.Duration(count) * time.Minute)
	for i := 0; i < count; i++ {
		idx := startIndex + i
		p.Lines = append(p.Lines, LogLine{
			Index:  idx,
			Ts:     base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339),
			Level:  logLevels[idx%len(logLevels)],
			Source: logSources[idx%len(logSources)],
			Msg:    fmt.Sprintf("%s (seq=%d)", logMsgs[idx%len(logMsgs)], idx),
		})
	}
	return p
}
