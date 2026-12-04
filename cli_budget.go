package main

import (
	"fmt"

	"usageforecast/internal/store"
)

func cmdBudget(args []string) error {
	fs := newFlagSet("budget")
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 && fs.Arg(0) != "show" {
		return fmt.Errorf("未知 budget 子命令 %q（支持: show）", fs.Arg(0))
	}
	doc, err := store.LoadBudgetsConfig(c.config)
	if err != nil {
		return fmt.Errorf("读取预算配置: %w", err)
	}
	fmt.Printf("人工预算区间（%s，周期 %d 天，更新于 %s）:\n", doc.Currency, doc.CycleDays, doc.UpdatedAt)
	for _, e := range doc.Entries {
		ref := e.Ref
		if ref == "" {
			ref = "全平台"
		}
		fmt.Printf("  %-28s %-8s %-40s %10.2f – %10.2f\n", e.ID, e.Scope, ref, e.Low, e.High)
		if e.Note != "" {
			fmt.Printf("      备注: %s\n", e.Note)
		}
	}
	return nil
}
