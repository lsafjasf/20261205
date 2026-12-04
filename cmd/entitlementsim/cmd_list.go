package main

import (
	"flag"
	"fmt"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/store"
)

func cmdListSimulations(st *store.Store, args []string) error {
	fs := flag.NewFlagSet("simulations", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	results, err := st.ListSimulations()
	if err != nil {
		return err
	}
	if len(results) == 0 {
		fmt.Println("暂无模拟结果")
		return nil
	}
	for _, result := range results {
		fmt.Printf("%s | %s | %s | %s | 生产触碰=%v\n",
			result.ID, opName(result.Operation), result.AccountID, result.Status, result.ProductionTouched)
	}
	return nil
}

func cmdListChanges(st *store.Store, args []string) error {
	fs := flag.NewFlagSet("changes", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	changes, err := st.ListChanges()
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		fmt.Println("暂无正式变更记录（模拟结果须审批通过后才会生成）")
		return nil
	}
	for _, change := range changes {
		line := fmt.Sprintf("%s | %s | %s | %s → %s",
			change.ID, opName(change.Operation), change.AccountID, change.PlanBefore, change.PlanAfter)
		if change.Grant != nil {
			line += fmt.Sprintf(" | 授权至 %s", change.Grant.ExpiresAt.Format("2006-01-02 15:04"))
		}
		fmt.Println(line)
	}
	return nil
}

func cmdRender(st *store.Store, cat domain.Catalog, args []string) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	id := fs.String("id", "", "模拟结果 ID")
	out := fs.String("out", "", "输出 HTML 路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id == "" {
		return fmt.Errorf("请通过 -id 指定模拟结果 ID")
	}
	result, err := st.LoadSimulation(*id)
	if err != nil {
		return err
	}
	path := *out
	if path == "" {
		path = st.ReportPath(result.ID)
	}
	return renderReport(st, cat, result, path)
}
