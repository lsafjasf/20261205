package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"tenantdeactivate/internal/state"
)

func cmdReset(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("reset", stderr)
	tenantID := fs.String("tenant", defaultTenant(), "租户 ID")
	dataDir := fs.String("data-dir", defaultDataDir(), "JSON 状态文件根目录")
	confirm := fs.Bool("confirm", false, "确认删除该租户的全部状态与产物")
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
	if !*confirm {
		fmt.Fprintf(stdout, "将清理租户 %s 的以下路径（加 --confirm 执行）:\n", *tenantID)
		for _, p := range store.TenantArtifactPaths(*tenantID) {
			fmt.Fprintln(stdout, "  -", p)
		}
		return 0
	}
	if err := store.ResetTenant(*tenantID); err != nil {
		fmt.Fprintf(stderr, "重置失败: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "租户 %s 的状态、检查点、审计与产物已清理。\n", *tenantID)
	return 0
}
