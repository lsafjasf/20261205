package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lsafjasf/driftguard/internal/baseline"
	"github.com/lsafjasf/driftguard/internal/mock"
	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/seed"
	"github.com/lsafjasf/driftguard/internal/service"
	"github.com/lsafjasf/driftguard/internal/state"
	"github.com/lsafjasf/driftguard/internal/validate"
)

func cmdDemo(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dataDir := fs.String("data", defaultDataDir(), "工作目录")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	fmt.Fprintf(out, "=== DriftGuard 演示：AI 配置漂移检测 ===\n数据目录: %s\n\n", *dataDir)
	root, err := state.Open(*dataDir)
	if err != nil {
		fmt.Fprintln(errOut, "错误:", err)
		return 1
	}
	fmt.Fprintln(out, "[1/4] 重置工作区，播种批准基线 v1、含 10 处手工改动的实际配置、13 条本地 mock 请求 ...")
	res, err := seed.Seed(root, true)
	if err != nil {
		fmt.Fprintln(errOut, "播种失败:", err)
		return 1
	}
	fmt.Fprintf(out, "      基线文件: %s\n      实际配置: %s\n      Mock 夹具: %s（预期漂移 %d 项）\n\n",
		res.BaselineFile, res.ActualFile, res.RequestsFile, res.ExpectedDrifts)
	svc, err := service.New(*dataDir)
	if err != nil {
		fmt.Fprintln(errOut, "错误:", err)
		return 1
	}
	fmt.Fprintln(out, "[2/4] Go 1.24 标准库校验四类配置 + 与批准基线逐字段比对 ...")
	fmt.Fprintln(out, "[3/4] 修复前：本地确定性 Mock 回放影响请求（不访问真实上游）...")
	fmt.Fprintln(out, "[4/4] 执行修复：自动恢复护栏字段；无法自动修复的差异写入审批 JSON；基线保持不动 ...")
	fmt.Fprintln(out)
	outcome, err := svc.Fix(seed.TenantID, false)
	if err != nil {
		fmt.Fprintln(errOut, "修复流程失败:", err)
		return 1
	}
	printReportSummary(out, outcome.Report)
	fmt.Fprintln(out)
	printPreviewSummary(out, outcome.Preview)
	fmt.Fprintln(out)
	fr := outcome.FixReport
	fmt.Fprintf(out, "修复结果: %s\n", fr.Message)
	fmt.Fprintf(out, "  自动修复 %d 项；审批 %d 项 → %s\n", len(fr.Applied), fr.ApprovalCount, fr.ApprovalFile)
	for _, fix := range fr.Applied {
		fmt.Fprintf(out, "  ✓ 自动恢复 %s %s.%s: %v → %v\n", model.DimensionCN(fix.Dimension), fix.EntityID, fix.Field, fix.From, fix.To)
	}
	for _, id := range fr.ApprovalIDs {
		fmt.Fprintf(out, "  ⏳ 待审批 %s\n", id)
	}
	fmt.Fprintf(out, "  基线哈希修复前后一致=%v（历史基线不可覆盖：%s）\n", fr.BaselinePreserved, fr.BaselineFile)
	fmt.Fprintf(out, "\n下一步：\n  漂移页  go run ./cmd/driftctl serve --data %s --addr :18180\n", *dataDir)
	fmt.Fprintf(out, "  审批JSON %s\n", fr.ApprovalFile)
	return 0
}

func cmdSeed(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dataDir := fs.String("data", defaultDataDir(), "工作目录")
	reset := fs.Bool("reset", false, "先删除数据目录再播种（演示可复现）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := state.Open(*dataDir)
	if err != nil {
		fmt.Fprintln(errOut, "错误:", err)
		return 1
	}
	res, err := seed.Seed(root, *reset)
	if err != nil {
		fmt.Fprintln(errOut, "播种失败（若基线已存在属正常：历史基线不可覆盖，可加 --reset 重建演示目录）:", err)
		return 1
	}
	fmt.Fprintf(out, "播种完成：租户 %s（预期漂移 %d 项）\n  基线: %s\n  实际: %s\n  Mock 请求: %s\n",
		res.Tenant, res.ExpectedDrifts, res.BaselineFile, res.ActualFile, res.RequestsFile)
	return 0
}

func cmdBaseline(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "用法: driftctl baseline approve|list ...")
		return 2
	}
	switch args[0] {
	case "approve":
		return cmdBaselineApprove(args[1:], out, errOut)
	case "list":
		return cmdBaselineList(args[1:], out, errOut)
	default:
		fmt.Fprintf(errOut, "未知 baseline 子命令 %q（支持 approve|list）\n", args[0])
		return 2
	}
}

func cmdBaselineApprove(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("baseline-approve", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dataDir := fs.String("data", defaultDataDir(), "工作目录")
	tenant := fs.String("tenant", "", "租户 ID（必填）")
	configPath := fs.String("config", "", "待批准的配置 JSON 文件（含 routes/prompts/models/toolPermissions）")
	by := fs.String("by", "cli-admin", "批准人")
	reason := fs.String("reason", "", "批准说明")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *tenant == "" || *configPath == "" {
		fmt.Fprintln(errOut, "baseline approve 需要 --tenant 与 --config")
		return 2
	}
	f, err := os.Open(*configPath)
	if err != nil {
		fmt.Fprintln(errOut, "读取配置失败:", err)
		return 1
	}
	defer f.Close()
	var cfg model.Config
	if err := validate.DecodeStrict(f, &cfg); err != nil {
		fmt.Fprintln(errOut, "配置 JSON 校验失败:", err)
		return 1
	}
	cfg.TenantID = *tenant
	if issues := validate.ValidateConfig(cfg); validate.HasErrors(issues) {
		fmt.Fprintln(errOut, "标准库语义校验未通过，拒绝批准基线：")
		for _, issue := range issues {
			if issue.Level == "error" {
				fmt.Fprintf(errOut, "  ERROR %s %s: %s\n", issue.Code, issue.Path, issue.Message)
			}
		}
		return 1
	}
	store := baseline.New(*dataDir)
	b := &model.Baseline{
		TenantID:   *tenant,
		ApprovedAt: time.Now().Format(time.RFC3339),
		ApprovedBy: *by,
		Reason:     *reason,
		Config:     cfg,
	}
	if prev, err := store.Latest(*tenant); err == nil {
		b.PrevSHA256 = prev.SHA256
	}
	if err := store.Save(b); err != nil {
		fmt.Fprintln(errOut, "保存基线失败:", err)
		return 1
	}
	saved, _ := store.Latest(*tenant)
	fmt.Fprintf(out, "已批准不可覆盖基线 v%d：%s\n  SHA-256: %s\n  历史记录: %s\n",
		saved.Version, store.FilePath(*tenant, saved.Version), saved.SHA256, store.HistoryPath(*tenant))
	return 0
}

func cmdBaselineList(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("baseline-list", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dataDir := fs.String("data", defaultDataDir(), "工作目录")
	tenant := fs.String("tenant", seed.TenantID, "租户 ID")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	metas, err := baseline.New(*dataDir).List(*tenant)
	if err != nil {
		fmt.Fprintln(errOut, "读取基线失败:", err)
		return 1
	}
	if len(metas) == 0 {
		fmt.Fprintf(out, "租户 %s 暂无基线\n", *tenant)
		return 0
	}
	fmt.Fprintf(out, "租户 %s 的历史基线（不可覆盖）：\n", *tenant)
	for _, m := range metas {
		fmt.Fprintf(out, "  v%04d  %s  by=%s  sha=%.16s  %s\n", m.Version, m.ApprovedAt, m.ApprovedBy, m.SHA256, m.File)
	}
	return 0
}

func cmdDetect(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("detect", flag.ContinueOnError)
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
	report, err := svc.Detect(*tenant)
	if err != nil {
		fmt.Fprintln(errOut, "检测失败:", err)
		return 1
	}
	printReportSummary(out, report)
	fmt.Fprintf(out, "  %s\n", strings.Join([]string{*dataDir, "reports", *tenant, "drift-latest.json"}, "/"))
	fmt.Fprintf(out, "\n报告已写入: %s\n", strings.Join([]string{*dataDir, "reports", *tenant, "drift-<timestamp>.json"}, "/"))
	return 0
}

func cmdPreview(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("preview", flag.ContinueOnError)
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
	preview, err := svc.Preview(*tenant)
	if err != nil {
		fmt.Fprintln(errOut, "预览失败:", err)
		return 1
	}
	printPreviewSummary(out, preview)
	fmt.Fprintf(out, "\n预览已写入: %s/reports/%s/impact-preview-latest.json\n", *dataDir, *tenant)
	return 0
}

func cmdFix(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("fix", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dataDir := fs.String("data", defaultDataDir(), "工作目录")
	tenant := fs.String("tenant", seed.TenantID, "租户 ID")
	dryRun := fs.Bool("dry-run", false, "只预览与给出修复计划，不写任何文件")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	svc, err := service.New(*dataDir)
	if err != nil {
		fmt.Fprintln(errOut, "错误:", err)
		return 1
	}
	outcome, err := svc.Fix(*tenant, *dryRun)
	if err != nil {
		fmt.Fprintln(errOut, "修复失败:", err)
		return 1
	}
	printReportSummary(out, outcome.Report)
	fmt.Fprintln(out)
	printPreviewSummary(out, outcome.Preview)
	fmt.Fprintln(out)
	fr := outcome.FixReport
	if *dryRun {
		fmt.Fprintln(out, "[dry-run] 以下为计划动作，未写入文件：")
		for _, fix := range fr.Applied {
			fmt.Fprintf(out, "  将自动恢复 %s %s.%s: %v → %v\n", fix.Dimension, fix.EntityID, fix.Field, fix.From, fix.To)
		}
		fmt.Fprintf(out, "  将写入审批 JSON 的差异 %d 项：\n", fr.ApprovalCount)
		for _, id := range fr.ApprovalIDs {
			fmt.Fprintf(out, "  ⏳ %s\n", id)
		}
		return 0
	}
	fmt.Fprintf(out, "修复结果: %s\n", fr.Message)
	for _, fix := range fr.Applied {
		fmt.Fprintf(out, "  ✓ 自动恢复 %s %s.%s: %v → %v\n", fix.Dimension, fix.EntityID, fix.Field, fix.From, fix.To)
	}
	for _, id := range fr.ApprovalIDs {
		fmt.Fprintf(out, "  ⏳ 待审批 %s\n", id)
	}
	fmt.Fprintf(out, "审批 JSON: %s\n", fr.ApprovalFile)
	fmt.Fprintf(out, "修复报告: %s/reports/%s/fix-latest.json\n", *dataDir, *tenant)
	fmt.Fprintf(out, "基线保留=%v（哈希 %s → %s）\n", fr.BaselinePreserved, fr.BaselineHashBefore[:12], fr.BaselineHashAfter[:12])
	return 0
}

func printPreviewSummary(w io.Writer, p *mock.PreviewResult) {
	fmt.Fprintf(w, "[preview] 本地 Mock 回放 %d 条样例请求；%d 条在基线/实际配置下结果不同\n",
		p.TotalRequests, p.Totals.AffectedRequests)
	fmt.Fprintf(w, "          模拟成功 基线=%d 实际=%d；工具拒绝 基线=%d 实际=%d；成本差 %d µUSD\n",
		p.Totals.BaselineOK, p.Totals.ActualOK, p.Totals.BaselineToolDenied, p.Totals.ActualToolDenied, p.Totals.CostDeltaMicro)
	for _, di := range p.DriftImpacts {
		fmt.Fprintf(w, "  - %s %s 命中 %d 请求 ｜ 基线: %s → 实际: %s\n",
			di.DriftID, di.DimensionCN, di.AffectedCount, truncateRunes(di.BaselineBehavior, 70), truncateRunes(di.ActualBehavior, 70))
	}
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}
