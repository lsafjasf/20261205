package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"tenantdeactivate/internal/state"
	"tenantdeactivate/internal/status"
)

func cmdStatus(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("status", stderr)
	tenantID := fs.String("tenant", defaultTenant(), "租户 ID")
	dataDir := fs.String("data-dir", defaultDataDir(), "JSON 状态文件根目录")
	asJSON := fs.Bool("json", false, "以 JSON 输出状态包")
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
	bundle := status.LoadBundle(store, *tenantID)
	if *asJSON {
		text, err := status.RenderJSON(bundle)
		if err != nil {
			fmt.Fprintf(stderr, "渲染 JSON 失败: %v\n", err)
			return 1
		}
		fmt.Fprint(stdout, text)
	} else {
		fmt.Fprint(stdout, status.Render(bundle))
	}
	if bundle.Tenant == nil {
		fmt.Fprintf(stderr, "租户 %s 的状态记录不存在，请先运行 init 或 demo\n", *tenantID)
		return 1
	}
	return 0
}
