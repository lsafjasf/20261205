// Package demo 提供端到端演示：在进程内启动本地 mock，
// 先注入一次分段故障验证“失败阻断 + JSON 记录”，再恢复执行至停用完成。
package demo

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"tenantdeactivate/internal/audit"
	"tenantdeactivate/internal/client"
	"tenantdeactivate/internal/flow"
	"tenantdeactivate/internal/mock"
	"tenantdeactivate/internal/seed"
	"tenantdeactivate/internal/state"
	"tenantdeactivate/internal/status"
)

// Options 控制演示行为。
type Options struct {
	DataDir      string
	TenantID     string
	Name         string
	Records      int
	SegmentSize  int
	FaultSegment int
	FaultTimes   int
	PurgeDelay   time.Duration
	Out          io.Writer
}

// DefaultOptions 返回与 CLI 默认值一致的演示选项。
func DefaultOptions() Options {
	return Options{
		DataDir:      "state",
		TenantID:     "t-1001",
		Name:         "示例租户（本地 mock 演示）",
		Records:      23,
		SegmentSize:  5,
		FaultSegment: 2, // 第三个分段（#2）首次尝试失败
		FaultTimes:   1,
		PurgeDelay:   30 * 24 * time.Hour,
		Out:          io.Discard,
	}
}

// Run 执行完整演示。演示中第一次 run 的预期失败不计为错误。
func Run(ctx context.Context, opts Options) error {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	logf := func(format string, args ...any) {
		fmt.Fprintf(out, format+"\n", args...)
	}

	fmt.Fprintln(out, "==============================================================")
	fmt.Fprintln(out, " 租户停用流程端到端演示（Go 1.24 标准库 · 本地 mock）")
	fmt.Fprintln(out, "==============================================================")

	store, err := state.NewStore(opts.DataDir)
	if err != nil {
		return err
	}
	if err := store.ResetTenant(opts.TenantID); err != nil {
		return fmt.Errorf("重置演示租户状态: %w", err)
	}
	if _, err := seed.Bootstrap(store, opts.TenantID, opts.Name, opts.Records, opts.SegmentSize); err != nil {
		return fmt.Errorf("播种样例数据: %w", err)
	}
	logf("[1/5] 已初始化租户 %s 与 %d 条本地数据记录（每段 %d 条）", opts.TenantID, opts.Records, opts.SegmentSize)

	mockServer := mock.NewServer()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("启动本地 mock 监听器: %w", err)
	}
	defer listener.Close()
	go func() { _ = http.Serve(listener, mockServer.Handler()) }()
	baseURL := "http://" + listener.Addr().String()
	mockClient := client.New(baseURL)
	if err := mockClient.Health(ctx); err != nil {
		return fmt.Errorf("本地 mock 健康检查失败: %w", err)
	}
	logf("[2/5] 本地 mock 已启动: %s（API Key / 模型权限 / 任务队列样例）", baseURL)

	aud := audit.New(store)
	faults := state.FaultPlan{Entries: []state.FaultEntry{{
		Target: "export", Segment: opts.FaultSegment, FailTimes: opts.FaultTimes,
	}}}

	logf("[3/5] 第一次执行：注入故障 export 分段 #%d 前 %d 次尝试失败（验证失败阻断）",
		opts.FaultSegment, opts.FaultTimes)
	orch1 := flow.New(flow.Config{
		Store: store, TenantID: opts.TenantID, Mock: mockClient, MockBaseURL: baseURL,
		Faults: faults, Audit: aud, SegmentSize: opts.SegmentSize,
		PurgeDelay: opts.PurgeDelay, Logf: logf,
	})
	if _, err := orch1.Run(ctx); err == nil {
		return fmt.Errorf("预期注入故障导致第一次执行失败，但流程竟然成功")
	} else {
		logf("    预期失败已捕获: %v", err)
	}

	bundle := status.LoadBundle(store, opts.TenantID)
	fmt.Fprint(out, status.Render(bundle))

	logf("[4/5] 第二次执行：移除注入故障，从 JSON 检查点分段恢复（跳过已完成分段）")
	orch2 := flow.New(flow.Config{
		Store: store, TenantID: opts.TenantID, Mock: mockClient, MockBaseURL: baseURL,
		Faults: state.FaultPlan{}, Audit: aud, SegmentSize: opts.SegmentSize,
		PurgeDelay: opts.PurgeDelay, Logf: logf,
	})
	rec, err := orch2.Run(ctx)
	if err != nil {
		return fmt.Errorf("恢复执行失败: %w", err)
	}
	if rec.Status != state.TenantDeactivated {
		return fmt.Errorf("恢复后租户状态应为 deactivated，实际为 %s", rec.Status)
	}

	finalBundle := status.LoadBundle(store, opts.TenantID)
	fmt.Fprint(out, status.Render(finalBundle))

	logf("[5/5] 演示完成。JSON 状态文件：")
	for _, p := range store.TenantArtifactPaths(opts.TenantID) {
		logf("    %s", p)
	}
	logf("可用命令复查：")
	logf("    go run ./cmd/tenant-deactivate status --tenant %s --data-dir %s", opts.TenantID, opts.DataDir)
	logf("    go run ./cmd/tenant-deactivate audit  --tenant %s --data-dir %s", opts.TenantID, opts.DataDir)
	logf("    go run ./cmd/tenant-deactivate mock --addr 127.0.0.1:18080   # 单独启动本地 mock")
	return nil
}
