package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"tenantdeactivate/internal/audit"
	"tenantdeactivate/internal/state"
)

func cmdAudit(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("audit", stderr)
	tenantID := fs.String("tenant", defaultTenant(), "租户 ID")
	dataDir := fs.String("data-dir", defaultDataDir(), "JSON 状态文件根目录")
	tail := fs.Int("tail", 0, "只显示最后 N 条（0 表示全部）")
	raw := fs.Bool("raw", false, "原样输出 JSONL")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	store, err := state.NewStore(*dataDir)
	if err != nil {
		fmt.Fprintf(stderr, "初始化状态存储失败: %v\n", err)
		return 1
	}
	entries, err := audit.New(store).Read(*tenantID)
	if err != nil {
		fmt.Fprintf(stderr, "读取审计流水失败: %v\n", err)
		return 1
	}
	if *tail > 0 && len(entries) > *tail {
		entries = entries[len(entries)-*tail:]
	}
	if len(entries) == 0 {
		fmt.Fprintf(stdout, "租户 %s 暂无审计记录（%s）\n", *tenantID, store.RelPath(store.AuditPath(*tenantID)))
		return 0
	}
	for _, e := range entries {
		if *raw {
			data, _ := json.Marshal(e)
			fmt.Fprintln(stdout, string(data))
			continue
		}
		fmt.Fprintf(stdout, "%s  [%-7s] %-28s %s\n",
			e.TS.Local().Format("2006-01-02 15:04:05"), e.Result, e.Action, e.Detail)
	}
	return 0
}
