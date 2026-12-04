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

	"tenantdeactivate/internal/demo"
)

func cmdDemo(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("demo", stderr)
	dataDir := fs.String("data-dir", defaultDataDir(), "JSON 状态文件根目录")
	tenantID := fs.String("tenant", defaultTenant(), "租户 ID")
	records := fs.Int("records", 23, "演示数据记录条数")
	segmentSize := fs.Int("segment-size", 5, "分段大小")
	faultSegment := fs.Int("fault-segment", 2, "注入故障的导出分段下标（从 0 开始）")
	faultTimes := fs.Int("fault-times", 1, "该分段前 N 次尝试失败")
	purgeDelay := fs.Duration("purge-delay", 30*24*time.Hour, "清除计划延迟")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	opts := demo.DefaultOptions()
	opts.Out = stdout
	opts.DataDir = *dataDir
	opts.TenantID = *tenantID
	opts.Records = *records
	opts.SegmentSize = *segmentSize
	opts.FaultSegment = *faultSegment
	opts.FaultTimes = *faultTimes
	opts.PurgeDelay = *purgeDelay
	if err := demo.Run(ctx, opts); err != nil {
		fmt.Fprintf(stderr, "\n演示失败: %v\n", err)
		return 1
	}
	return 0
}
