package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"tenantdeactivate/internal/audit"
	"tenantdeactivate/internal/purge"
	"tenantdeactivate/internal/state"
)

func cmdPurge(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("purge", stderr)
	tenantID := fs.String("tenant", defaultTenant(), "租户 ID")
	dataDir := fs.String("data-dir", defaultDataDir(), "JSON 状态文件根目录")
	force := fs.Bool("force", false, "忽略计划时间立即执行清除")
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
	schedule, err := purge.ExecuteDue(store, audit.New(store), *tenantID, time.Now(), *force)
	if err != nil {
		if errors.Is(err, purge.ErrNotDue) {
			fmt.Fprintf(stdout, "清除计划 %s 尚未到期：计划时间 %s（使用 --force 可立即执行）\n",
				schedule.PurgeID, schedule.ScheduledAt.Local().Format("2006-01-02 15:04:05"))
			return 0
		}
		fmt.Fprintf(stderr, "执行数据清除失败: %v\n", err)
		return 1
	}
	if schedule.Status == state.PurgeCompleted && schedule.CompletedAt != nil {
		fmt.Fprintf(stdout, "数据清除已完成: %s，清除导出包 %d 个，完成于 %s\n",
			schedule.PurgeID, len(schedule.ExportBundles), schedule.CompletedAt.Local().Format("2006-01-02 15:04:05"))
	} else {
		fmt.Fprintf(stdout, "数据清除计划已执行: %s\n", schedule.PurgeID)
	}
	return 0
}
