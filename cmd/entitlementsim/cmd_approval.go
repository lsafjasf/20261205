package main

import (
	"flag"
	"fmt"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/report"
)

func cmdApprove(a *app, cat domain.Catalog, args []string) error {
	fs := flag.NewFlagSet("approve", flag.ContinueOnError)
	id := fs.String("id", "", "模拟结果 ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id == "" {
		return fmt.Errorf("请通过 -id 指定模拟结果 ID")
	}
	change, err := a.approve.Approve(*id)
	if err != nil {
		return err
	}
	result, err := a.engine.LoadResult(*id)
	if err != nil {
		return err
	}
	pagePath := report.DefaultPath(a.engine.StoreRoot(), result.ID)
	if err := report.WriteFile(pagePath, result, cat); err != nil {
		return err
	}
	fmt.Printf("审批通过，正式变更已生成: %s\n", change.ID)
	fmt.Printf("  操作: %s | 套餐 %s → %s | 状态 %s → %s\n",
		opName(change.Operation), change.PlanBefore, change.PlanAfter, change.StatusBefore, change.StatusAfter)
	fmt.Printf("  变更记录 JSON: %s/changes/%s.json\n", a.engine.StoreRoot(), change.ID)
	fmt.Printf("  模拟页已更新:  %s\n", pagePath)
	if change.Grant != nil {
		fmt.Printf("  临时授权有效期至: %s\n", change.Grant.ExpiresAt.Format("2006-01-02 15:04:05"))
	}
	return nil
}

func cmdReject(a *app, args []string) error {
	fs := flag.NewFlagSet("reject", flag.ContinueOnError)
	id := fs.String("id", "", "模拟结果 ID")
	reason := fs.String("reason", "", "拒绝原因")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id == "" {
		return fmt.Errorf("请通过 -id 指定模拟结果 ID")
	}
	if err := a.approve.Reject(*id, *reason); err != nil {
		return err
	}
	fmt.Printf("模拟 %s 已拒绝，生产权益未做任何修改\n", *id)
	return nil
}
