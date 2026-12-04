package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/store"
)

func cmdTraffic(args []string) error {
	if len(args) == 0 {
		return trafficList(args)
	}
	switch args[0] {
	case "list", "show":
		return trafficList(args[1:])
	case "adjust":
		return trafficAdjust(args[1:])
	case "-h", "--help", "help":
		fmt.Fprintln(os.Stderr, "用法: usageforecast traffic [list|adjust]")
		return nil
	default:
		return fmt.Errorf("未知 traffic 子命令 %q（支持 list/adjust）", args[0])
	}
}

func trafficList(args []string) error {
	fs := newFlagSet("traffic list")
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	log, err := ensureTrafficBaseline(c)
	if err != nil {
		return err
	}
	fmt.Printf("人工流量调整版本（%d 条，按时间顺序）:\n", len(log.Adjustments))
	for _, a := range log.Adjustments {
		fmt.Printf("  %-22s %s  scope=%-40s factor=%.2f×  operator=%s\n",
			a.VersionID, a.CreatedAt, a.Scope, a.Factor, a.Operator)
		if a.Reason != "" {
			fmt.Printf("      原因: %s\n", a.Reason)
		}
	}
	return nil
}

func trafficAdjust(args []string) error {
	fs := newFlagSet("traffic adjust")
	c := bindCommon(fs)
	scope := fs.String("scope", "all", "调整范围: all | feature:<id> | model:<id> | slice:<功能|模型|上下文>")
	factor := fs.Float64("factor", 0, "流量系数，例如 1.12 表示上调 12%%（必须 > 0）")
	operator := fs.String("operator", "unknown", "操作人")
	reason := fs.String("reason", "", "调整原因")
	cycle := fs.String("cycle", "", "适用周期 ID（可选，如 2026-12）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *factor <= 0 {
		return fmt.Errorf("--factor 必须为正数（如 1.12 / 0.85）")
	}
	if err := validateTrafficScope(*scope); err != nil {
		return err
	}
	log, err := ensureTrafficBaseline(c)
	if err != nil {
		return err
	}
	vid := "tv-" + nowUTC().Format("20060102T150405") + fmt.Sprintf("-%03d", time.Now().Nanosecond()/1e6)
	adj := domain.TrafficAdjustment{
		VersionID: vid,
		CreatedAt: nowUTC().Format(time.RFC3339),
		Operator:  *operator,
		Reason:    *reason,
		Scope:     *scope,
		Factor:    *factor,
		CycleID:   *cycle,
		Source:    "cli-adjust",
	}
	log, err = store.AppendTrafficAdjustment(c.dir, adj)
	if err != nil {
		return err
	}
	fmt.Printf("已保留流量调整版本 %s：scope=%s factor=%.2f×（共 %d 条版本）。\n", vid, *scope, *factor, len(log.Adjustments))
	fmt.Println("后续 forecast 会解析该版本并把系数应用到对应切片，结果中记录 traffic_version。")
	return nil
}

func validateTrafficScope(scope string) error {
	if scope == "all" {
		return nil
	}
	for _, prefix := range []string{"feature:", "model:", "slice:"} {
		if strings.HasPrefix(scope, prefix) && len(scope) > len(prefix) {
			return nil
		}
	}
	return fmt.Errorf("非法 scope %q；应为 all、feature:<id>、model:<id> 或 slice:<功能|模型|上下文>", scope)
}
