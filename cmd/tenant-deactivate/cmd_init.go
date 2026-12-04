package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"tenantdeactivate/internal/seed"
	"tenantdeactivate/internal/state"
)

func cmdInit(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("init", stderr)
	tenantID := fs.String("tenant", defaultTenant(), "租户 ID")
	name := fs.String("name", "示例租户", "租户名称")
	dataDir := fs.String("data-dir", defaultDataDir(), "JSON 状态文件根目录")
	records := fs.Int("records", 23, "生成的本地数据记录条数")
	segmentSize := fs.Int("segment-size", 5, "导出/删除分段大小")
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
	rec, err := seed.Bootstrap(store, *tenantID, *name, *records, *segmentSize)
	if err != nil {
		fmt.Fprintf(stderr, "初始化租户失败: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "租户已就绪: %s（%s，状态 %s）\n", rec.TenantID, rec.Name, rec.Status)
	fmt.Fprintf(stdout, "数据记录目录: %s（%d 条，分段大小 %d）\n", store.RelPath(store.RecordDir(*tenantID)), *records, *segmentSize)
	fmt.Fprintln(stdout, "下一步:")
	fmt.Fprintln(stdout, "  1) tenant-deactivate mock --addr 127.0.0.1:18080   # 另开终端启动本地 mock")
	fmt.Fprintf(stdout, "  2) tenant-deactivate run --tenant %s\n", *tenantID)
	fmt.Fprintf(stdout, "  3) tenant-deactivate status --tenant %s\n", *tenantID)
	return 0
}
