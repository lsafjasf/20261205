package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/lsafjasf/driftguard/internal/drift"
	"github.com/lsafjasf/driftguard/internal/mock"
	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/seed"
	"github.com/lsafjasf/driftguard/internal/service"
	"github.com/lsafjasf/driftguard/internal/web"
)

func cmdApprovals(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "用法: driftctl approvals list|approve|reject ...")
		return 2
	}
	switch args[0] {
	case "list":
		return cmdApprovalsList(args[1:], out, errOut)
	case "approve":
		return cmdApprovalDecision(args[1:], out, errOut, "approved")
	case "reject":
		return cmdApprovalDecision(args[1:], out, errOut, "rejected")
	default:
		fmt.Fprintf(errOut, "未知 approvals 子命令 %q\n", args[0])
		return 2
	}
}

func cmdApprovalsList(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("approvals-list", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dataDir := fs.String("data", defaultDataDir(), "工作目录")
	tenant := fs.String("tenant", seed.TenantID, "租户 ID")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	svc, err := service.New(*dataDir)
	if err != nil {
		fmt.Fprintln(errOut, "错误:", err)
		return 1
	}
	queue, err := svc.Root.LoadApprovalQueue(*tenant)
	if err != nil {
		fmt.Fprintln(errOut, "读取审批 JSON 失败（请先运行 driftctl fix）:", err)
		return 1
	}
	fmt.Fprintf(out, "审批队列 %s（%s，状态 %s，共 %d 项）\n文件: %s\n\n",
		queue.QueueID, queue.GeneratedAt, queue.Status, queue.Count, svc.Root.ApprovalQueuePath(*tenant))
	for _, item := range queue.Items {
		fmt.Fprintf(out, "  %s [%s/%s] %s %s\n", item.ApprovalID, item.Severity, item.DimensionCN, item.Path, item.Status)
		fmt.Fprintf(out, "      基线: %s\n      实际: %s\n", drift.FormatValue(item.BaselineValue), drift.FormatValue(item.ActualValue))
		if item.Actor != "" {
			fmt.Fprintf(out, "      手工操作人: %s @ %s\n", item.Actor, item.EditAt)
		}
		fmt.Fprintf(out, "      建议: %s\n", item.SuggestedAction)
		if item.ImpactSummary != "" {
			fmt.Fprintf(out, "      影响: %s\n", item.ImpactSummary)
		}
	}
	return 0
}

func cmdApprovalDecision(args []string, out, errOut io.Writer, decision string) int {
	fs := flag.NewFlagSet("approval-decision", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dataDir := fs.String("data", defaultDataDir(), "工作目录")
	tenant := fs.String("tenant", seed.TenantID, "租户 ID")
	approvalID := fs.String("id", "", "审批号，如 APV-XXXXXXXXXXXX")
	by := fs.String("by", "reviewer", "审批人")
	note := fs.String("note", "", "审批备注")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *approvalID == "" {
		fmt.Fprintln(errOut, "approvals approve/reject 需要 --id APV-...")
		return 2
	}
	svc, err := service.New(*dataDir)
	if err != nil {
		fmt.Fprintln(errOut, "错误:", err)
		return 1
	}
	queue, err := svc.DecideApproval(*tenant, *approvalID, decision, *by, *note)
	if err != nil {
		fmt.Fprintln(errOut, "审批失败:", err)
		return 1
	}
	fmt.Fprintf(out, "审批项 %s 已标记为 %s（by %s）；队列状态=%s，剩余待审批 %d 项\n",
		*approvalID, decision, *by, queue.Status, countPending(queue))
	fmt.Fprintf(out, "审批 JSON: %s\n", svc.Root.ApprovalQueuePath(*tenant))
	return 0
}

func countPending(q *model.ApprovalQueue) int {
	pending := 0
	for _, item := range q.Items {
		if item.Status == "pending" {
			pending++
		}
	}
	return pending
}

func cmdServe(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dataDir := fs.String("data", defaultDataDir(), "工作目录")
	addr := fs.String("addr", ":18180", "监听地址")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	svc, err := service.New(*dataDir)
	if err != nil {
		fmt.Fprintln(errOut, "错误:", err)
		return 1
	}
	if err := svc.EnsureSeeded(); err != nil {
		fmt.Fprintln(errOut, "播种演示数据失败:", err)
		return 1
	}
	tenant := seed.TenantID
	if _, err := os.Stat(filepath.Join(*dataDir, "reports", tenant, "drift-latest.json")); os.IsNotExist(err) {
		fmt.Fprintln(out, "[serve] 未发现漂移报告，自动执行一次 detect + preview（只读分析，不修改配置）...")
		if _, err := svc.Detect(tenant); err != nil {
			fmt.Fprintln(errOut, "自动检测失败:", err)
		}
		if _, err := svc.Preview(tenant); err != nil {
			fmt.Fprintln(errOut, "自动预览失败:", err)
		}
	}
	handler, err := web.New(svc)
	if err != nil {
		fmt.Fprintln(errOut, "页面模板初始化失败:", err)
		return 1
	}
	server := &http.Server{Addr: *addr, Handler: handler.Handler()}
	fmt.Fprintf(out, "漂移页（只读）已启动: %s\n", displayURL(*addr))
	fmt.Fprintf(out, "  页面: %s/?tenant=%s\n", displayURLNoSlash(*addr), tenant)
	fmt.Fprintln(out, "  API : /api/drift /api/preview /api/approvals /api/baseline /api/fix /healthz")
	fmt.Fprintln(out, "  按 Ctrl+C 停止")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(errOut, "HTTP 服务失败:", err)
		return 1
	}
	return 0
}

func cmdMock(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("mock", flag.ContinueOnError)
	fs.SetOutput(errOut)
	addr := fs.String("addr", "127.0.0.1:18181", "本地 mock 监听地址")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	server := &http.Server{Addr: *addr, Handler: mock.NewHandler()}
	fmt.Fprintf(out, "本地 Mock 服务已启动: %s\n", displayURLNoSlash(*addr))
	fmt.Fprintln(out, "  POST /v1/chat/completions | POST /v1/embeddings | POST /v1/tools/{name} | GET /echo | GET /healthz")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(errOut, "Mock 服务失败:", err)
		return 1
	}
	return 0
}

func displayURL(addr string) string {
	return displayURLNoSlash(addr) + "/"
}

func displayURLNoSlash(addr string) string {
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return strings.TrimSuffix(addr, "/")
	}
	host := addr
	if strings.HasPrefix(addr, ":") {
		host = "127.0.0.1" + addr
	}
	return "http://" + host
}
