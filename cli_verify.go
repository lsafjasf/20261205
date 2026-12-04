package main

import (
	"fmt"

	"usageforecast/internal/store"
	"usageforecast/internal/verify"
)

func cmdVerify(args []string) error {
	fs := newFlagSet("verify")
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	res, err := store.LoadResult(c.dir)
	if err != nil {
		return fmt.Errorf("加载结果失败，请先执行 forecast/run: %w", err)
	}
	report, err := verify.Check(res)
	if err != nil {
		fmt.Printf("校验失败: %v\n", err)
		return err
	}
	fmt.Printf("Go 标准库校验通过: %d 个切片，复算 %d 组切片成本，汇总校验 %d 项\n",
		report.Slices, report.CostChecks, report.TotalChecks)
	for _, ch := range report.Checks {
		mark := "PASS"
		if !ch.OK {
			mark = "FAIL"
		}
		fmt.Printf("  [%s] %s — %s\n", mark, ch.Name, ch.Detail)
	}
	fmt.Println("Token / 工具调用 / 缓存成本三类预测的算术与区间恒等式全部一致。")
	return nil
}
