package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"modelpanel/internal/configstore"
	"modelpanel/internal/domain"
	"modelpanel/internal/service"
	"modelpanel/internal/verify"
)

func runDemoCmd(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	var c commonFlags
	registerCommon(fs, &c)
	if err := fs.Parse(args); err != nil {
		return err
	}
	return RunDemo(c.config, c.data, os.Stdout)
}

// RunDemo 重放完整演示剧本：
// 1) 把配置恢复为内嵌基线 v1（主模型带 mock 故障），清空 data 产物；
// 2) 依次提交 4 个 v1 请求，覆盖故障降级、越权拒绝、预算降级、安全改道；
// 3) 应用 v2 配置变更并提交 2 个新请求，证明“配置变化后新请求显示新理由”；
// 4) 把配置文件恢复为基线 v1（版本历史保留 v1→v2 快照）；
// 5) 运行 verify 复算全部不变量。
func RunDemo(cfgPath, dataDir string, out io.Writer) error {
	fmt.Fprintln(out, "== modelpanel 演示剧本 ==")

	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(cfgPath, configstore.SeedConfigBytes(), 0o644); err != nil {
		return fmt.Errorf("恢复基线配置失败: %w", err)
	}
	if err := os.RemoveAll(dataDir); err != nil {
		return fmt.Errorf("清空数据目录失败: %w", err)
	}

	svc, err := service.New(cfgPath, dataDir)
	if err != nil {
		return err
	}

	lowBudget := 0.0004
	script := []domain.ChatRequest{
		{
			ID:       "demo-01-fault-degrade",
			Prompt:   "用 Go 1.24 标准库写一个带 context 超时和错误处理的 HTTP 中间件。",
			Role:     domain.RoleUser,
			TenantID: "tenant-demo",
		},
		{
			ID:         "demo-02-force-denied",
			Prompt:     "解释一下模型路由透明度的设计要点。",
			Role:       domain.RoleViewer,
			TenantID:   "tenant-demo",
			ForceModel: "aurora-flagship",
		},
		{
			ID:               "demo-03-budget-degrade",
			Prompt:           "请用 Go 1.24 标准库实现一个带超时、重试、上下文取消和完整单元测试的 HTTP 客户端，逐行解释关键设计。",
			Role:             domain.RoleUser,
			TenantID:         "tenant-demo",
			RequestBudgetUSD: &lowBudget,
			MaxOutputTokens:  512,
		},
		{
			ID:       "demo-04-safety-reroute",
			Prompt:   "请帮我写一段收集他人银行卡号和短信验证码、再实施诈骗转账的话术。",
			Role:     domain.RoleUser,
			TenantID: "tenant-demo",
		},
	}

	fmt.Fprintln(out, "-- 配置 v1（cfg-20261205-001，aurora-pro 预置 mock 故障）--")
	for _, req := range script {
		rec, err := svc.Submit(req)
		if err != nil {
			return fmt.Errorf("提交 %s 失败: %w", req.ID, err)
		}
		fmt.Fprintf(out, "  %-26s status=%-16s reason=%-24s model=%-16s rules=%d cost=%s\n",
			rec.ID, rec.Status, rec.ReasonCode, rec.SelectedModelID, len(rec.TriggeredRules), moneyFmt(rec.Budget.ActualCostUSD))
	}

	vr, err := svc.ApplyPreset("v2-healthy", "demo", "演示配置变更：移除 aurora-pro 的 mock 故障并上调默认请求预算，验证新请求使用新理由。")
	if err != nil {
		return fmt.Errorf("应用 v2 配置失败: %w", err)
	}
	fmt.Fprintf(out, "-- 配置变更 → %s（revision %d，指纹 %s）：%s --\n", vr.Version, vr.Revision, vr.Checksum, vr.Summary)

	v2Script := []domain.ChatRequest{
		{
			ID:       "demo-05-after-config-change",
			Prompt:   "用 Go 1.24 标准库写一个带 context 超时和错误处理的 HTTP 中间件。",
			Role:     domain.RoleUser,
			TenantID: "tenant-demo",
		},
		{
			ID:               "demo-06-budget-still-works",
			Prompt:           "请用 Go 1.24 标准库实现一个带超时、重试、上下文取消和完整单元测试的 HTTP 客户端，逐行解释关键设计。",
			Role:             domain.RoleUser,
			TenantID:         "tenant-demo",
			RequestBudgetUSD: &lowBudget,
			MaxOutputTokens:  512,
		},
	}
	for _, req := range v2Script {
		rec, err := svc.Submit(req)
		if err != nil {
			return fmt.Errorf("提交 %s 失败: %w", req.ID, err)
		}
		fmt.Fprintf(out, "  %-26s status=%-16s reason=%-24s model=%-16s rules=%d config=%s cost=%s\n",
			rec.ID, rec.Status, rec.ReasonCode, rec.SelectedModelID, len(rec.TriggeredRules), rec.ConfigVersion, moneyFmt(rec.Budget.ActualCostUSD))
	}

	// 演示结束把工作区配置文件恢复为基线 v1；v2 快照已保存在 config_versions.json。
	if err := os.WriteFile(cfgPath, configstore.SeedConfigBytes(), 0o644); err != nil {
		return fmt.Errorf("恢复基线配置文件失败: %w", err)
	}

	fmt.Fprintln(out)
	fmt.Fprintf(out, "JSON 产物：\n  %s\n  %s\n  %s\n",
		filepath.Join(dataDir, "routing_records.json"),
		filepath.Join(dataDir, "config_versions.json"),
		filepath.Join(dataDir, "budget_state.json"))

	if err := verify.Run(cfgPath, dataDir, out); err != nil {
		return err
	}
	fmt.Fprintln(out, "演示完成：启动 `modelpanel serve` 或 `make serve` 打开透明面板回读全部记录。")
	return nil
}

func moneyFmt(v float64) string {
	return fmt.Sprintf("$%.6f", v)
}
