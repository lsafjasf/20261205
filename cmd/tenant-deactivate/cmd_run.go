package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os/signal"
	"syscall"
	"time"

	"tenantdeactivate/internal/audit"
	"tenantdeactivate/internal/client"
	"tenantdeactivate/internal/flow"
	"tenantdeactivate/internal/state"
	"tenantdeactivate/internal/status"
)

func cmdRun(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("run", stderr)
	tenantID := fs.String("tenant", defaultTenant(), "租户 ID")
	dataDir := fs.String("data-dir", defaultDataDir(), "JSON 状态文件根目录")
	mockURL := fs.String("mock", defaultMockURL(), "本地 mock 基础地址")
	purgeDelay := fs.Duration("purge-delay", 720*time.Hour, "数据清除计划延迟（0 表示立即到期）")
	var faults faultList
	fs.Var(&faults, "fault", "故障注入规格，可重复，如 export:2:1")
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

	plan, err := store.LoadFaultPlan()
	if err != nil {
		fmt.Fprintf(stderr, "读取 faults.json 失败: %v\n", err)
		return 1
	}
	plan.Entries = append(plan.Entries, []state.FaultEntry(faults)...)

	mockClient := client.New(*mockURL)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := mockClient.Health(ctx); err != nil {
		fmt.Fprintf(stderr, "无法连接本地 mock（%s）: %v\n", *mockURL, err)
		fmt.Fprintln(stderr, "请先在另一个终端运行: tenant-deactivate mock --addr 127.0.0.1:18080")
		return 1
	}

	logf := func(format string, args ...any) { fmt.Fprintf(stdout, format+"\n", args...) }
	orch := flow.New(flow.Config{
		Store:       store,
		TenantID:    *tenantID,
		Mock:        mockClient,
		MockBaseURL: *mockURL,
		Faults:      plan,
		Audit:       audit.New(store),
		PurgeDelay:  *purgeDelay,
		Logf:        logf,
	})

	_, runErr := orch.Run(ctx)
	bundle := status.LoadBundle(store, *tenantID)
	fmt.Fprint(stdout, status.Render(bundle))

	if runErr != nil {
		fmt.Fprintf(stderr, "\n停用流程未完成（租户保持 frozen，失败原因已写入 JSON）: %v\n", runErr)
		return 1
	}
	fmt.Fprintf(stdout, "\n租户 %s 已完成停用（status=deactivated）。\n", *tenantID)
	return 0
}
