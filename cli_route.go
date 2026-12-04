package main

import (
	"flag"
	"fmt"
	"os"

	"modelpanel/internal/domain"
	"modelpanel/internal/service"
)

func runRouteCmd(args []string) error {
	fs := flag.NewFlagSet("route", flag.ContinueOnError)
	var c commonFlags
	prompt := fs.String("prompt", "", "请求文本（与 --messages 二选一或叠加）")
	role := fs.String("role", domain.RoleUser, "调用方角色 viewer/user/admin")
	tenant := fs.String("tenant", "tenant-cli", "租户 ID")
	user := fs.String("user", "user-cli", "用户 ID")
	budget := fs.Float64("budget", -1, "本次请求预算上限美元（负数表示用配置默认）")
	maxOut := fs.Int("max-out", 0, "最大输出 token")
	prefer := fs.String("prefer", "", "偏好模型 ID")
	force := fs.String("force", "", "强制模型 ID（越界返回 403 记录）")
	scenario := fs.String("scenario", "", "mock 场景：config/healthy/primary_outage/primary_rate_limit/all_down")
	registerCommon(fs, &c)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *prompt == "" {
		return fmt.Errorf("route 子命令需要 --prompt \"请求文本\"（可用 modelpanel help 查看用法）")
	}

	configPath, dataDir := c.config, c.data
	if configPath == "" {
		configPath = defaultConfigPath
	}
	if dataDir == "" {
		dataDir = defaultDataDir
	}
	svc, err := service.New(configPath, dataDir)
	if err != nil {
		return err
	}
	req := domain.ChatRequest{
		Prompt:          *prompt,
		Role:            *role,
		TenantID:        *tenant,
		UserID:          *user,
		MaxOutputTokens: *maxOut,
		PreferModel:     *prefer,
		ForceModel:      *force,
		Scenario:        *scenario,
	}
	if *budget >= 0 {
		b := *budget
		req.RequestBudgetUSD = &b
	}
	rec, err := svc.Submit(req)
	if err != nil {
		return err
	}
	return printRecord(os.Stdout, rec)
}
