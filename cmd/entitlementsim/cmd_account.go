package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"time"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/store"
)

func cmdInit(st *store.Store, cat domain.Catalog, args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	accountID := fs.String("account", "acct-demo", "账户 ID")
	planID := fs.String("plan", "p-free", "初始套餐 ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	plan, err := cat.Plan(*planID)
	if err != nil {
		return err
	}
	now := time.Now()
	account := domain.AccountState{
		AccountID: *accountID,
		PlanID:    plan.ID,
		Status:    domain.AccountActive,
		Base:      plan.Entitlements(),
		Grants:    []domain.TempGrant{},
		Version:   1,
		UpdatedAt: now,
	}
	if err := st.SaveAccount(account); err != nil {
		return err
	}
	fmt.Printf("已初始化账户 %s，套餐 %s（%s）\n", account.AccountID, plan.ID, plan.Name)
	return nil
}

func cmdAccount(st *store.Store, args []string) error {
	fs := flag.NewFlagSet("account", flag.ContinueOnError)
	accountID := fs.String("account", "acct-demo", "账户 ID")
	raw := fs.Bool("json", false, "输出原始 JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	account, err := st.LoadAccount(*accountID)
	if err != nil {
		return err
	}
	if *raw {
		data, err := json.MarshalIndent(account, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}
	now := time.Now()
	effective := account.EffectiveEntitlements(now)
	fmt.Printf("账户 %s | 套餐 %s | 状态 %s | 版本 v%d\n", account.AccountID, account.PlanID, account.Status, account.Version)
	fmt.Printf("有效权益（%s）:\n", now.Format("2006-01-02 15:04:05"))
	fmt.Printf("  模型: %v\n", effective.Models)
	fmt.Printf("  工具: %v\n", effective.Tools)
	fmt.Printf("  上下文窗口: %d tokens\n", effective.ContextWindow)
	fmt.Printf("  并发额度: %d\n", effective.Concurrency)
	if len(account.Grants) > 0 {
		fmt.Printf("临时授权记录: %d 条（生效中 %d 条）\n", len(account.Grants), len(account.ActiveGrants(now)))
	}
	return nil
}
