// Command driftctl is the CLI for AI configuration drift detection:
// seed a demo tenant, approve immutable baselines, detect drift across
// routes/prompts/models/tool permissions, preview impact via a local mock,
// run preview-gated remediation and serve the read-only drift page.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lsafjasf/driftguard/internal/model"
)

// Version is the CLI version printed by `driftctl version`.
const Version = "1.0.0"

const usageText = `driftctl — AI 配置漂移检测（路由 / 提示词 / 模型 / 工具权限）

用法:
  driftctl demo [--data drift-data]
      一键演示：重置并播种 Acme 租户（不可覆盖基线 + 10 处手工漂移 +
      13 条本地 mock 请求），执行检测、修复前预览、自动修复与审批 JSON。
  driftctl seed [--data DIR] [--reset]
      写入演示基线、实际配置与 mock 请求夹具（不执行检测/修复）。
  driftctl baseline approve --tenant T --config config.json [--by 人] [--reason 文本]
      Go 1.24 标准库校验后追加不可覆盖基线版本（vNNNN.json, 0444）。
  driftctl baseline list --tenant T [--data DIR]
      列出租户历史基线版本与哈希。
  driftctl detect  --tenant T [--data DIR]
      校验实际配置并与最新批准基线逐字段比对，写入漂移报告 JSON。
  driftctl preview --tenant T [--data DIR]
      本地确定性 mock 回放样例请求，输出修复前影响预览 JSON。
  driftctl fix --tenant T [--data DIR] [--dry-run]
      强制顺序：检测 → 预览影响 → 自动修复护栏字段 → 审批 JSON；
      基线不变，无法自动修复的差异写入 pending-approvals.json。
  driftctl approvals list|approve|reject ...
      list 查看审批 JSON；approve/reject --tenant T --id APV-xxxx [--by 人]
  driftctl serve --data DIR [--addr :18180]
      启动只读漂移页（HTML + JSON API）。
  driftctl mock [--addr 127.0.0.1:18181]
      启动独立本地 mock AI/工具 HTTP 服务。

全局: --data DIR（默认 $DRIFT_DATA 或 ./drift-data）
示例: make demo && make serve`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stdout, usageText)
		return 0
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, usageText)
		return 0
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "driftctl %s (Go 1.24 standard library only)\n", Version)
		return 0
	case "demo":
		return cmdDemo(args[1:], stdout, stderr)
	case "seed":
		return cmdSeed(args[1:], stdout, stderr)
	case "baseline":
		return cmdBaseline(args[1:], stdout, stderr)
	case "detect":
		return cmdDetect(args[1:], stdout, stderr)
	case "preview":
		return cmdPreview(args[1:], stdout, stderr)
	case "fix":
		return cmdFix(args[1:], stdout, stderr)
	case "approvals":
		return cmdApprovals(args[1:], stdout, stderr)
	case "serve":
		return cmdServe(args[1:], stdout, stderr)
	case "mock":
		return cmdMock(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "未知命令: %q\n\n", args[0])
		fmt.Fprintln(stderr, usageText)
		return 2
	}
}

func defaultDataDir() string {
	if v := strings.TrimSpace(os.Getenv("DRIFT_DATA")); v != "" {
		return v
	}
	return "drift-data"
}

func printReportSummary(w io.Writer, report *model.Report) {
	s := report.Summary
	fmt.Fprintf(w, "[detect] 租户 %s ｜ 基线 v%d ｜ 基线哈希 %.12s\n", report.TenantID, report.BaselineVersion, report.BaselineSHA256)
	fmt.Fprintf(w, "[validate] 实际配置校验：%d 个 error，%d 个 warning\n", s.ValidationErrors, s.ValidationWarnings)
	fmt.Fprintf(w, "[drift] 共 %d 项差异：可自动修复 %d，待审批 %d，匹配手工编辑 %d\n",
		s.Total, s.AutoFixable, s.ApprovalRequired, s.ManualConfirmed)
	for _, d := range report.Drifts {
		actor := d.Actor
		if actor == "" {
			actor = "未知（未匹配编辑日志）"
		}
		action := "自动修复"
		if !d.AutoFixable {
			action = "进入审批"
		}
		fmt.Fprintf(w, "  - [%s/%s] %s %s %s ｜ 操作人=%s ｜ %s\n",
			d.Severity, d.Kind, d.DimensionCN, d.Path, d.ID, actor, action)
	}
}
