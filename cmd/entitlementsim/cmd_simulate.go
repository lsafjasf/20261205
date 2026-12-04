package main

import (
	"flag"
	"fmt"
	"strings"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/engine"
	"entitlementsim/internal/report"
)

func cmdSimulate(a *app, cat domain.Catalog, args []string) error {
	fs := flag.NewFlagSet("simulate", flag.ContinueOnError)
	accountID := fs.String("account", "acct-demo", "账户 ID")
	op := fs.String("op", "", "操作: upgrade|downgrade|deactivate|temp_auth")
	targetPlan := fs.String("plan", "", "目标套餐 ID（升级/降级必填）")
	models := fs.String("models", "", "临时授权模型，逗号分隔")
	tools := fs.String("tools", "", "临时授权工具，逗号分隔")
	context := fs.Int("context", 0, "临时授权上下文窗口")
	concurrency := fs.Int("concurrency", 0, "临时授权并发额度")
	ttl := fs.Duration("ttl", 0, "临时授权时长，如 72h")
	reason := fs.String("reason", "", "变更/授权原因")
	out := fs.String("out", "", "HTML 模拟页输出路径，默认 data/reports/<模拟ID>.html")
	if err := fs.Parse(args); err != nil {
		return err
	}

	req := engine.Request{
		AccountID:  *accountID,
		Operation:  domain.Operation(*op),
		TargetPlan: *targetPlan,
		Reason:     *reason,
	}
	if req.Operation == domain.OpTempAuth {
		req.Grant = &domain.GrantSpec{
			Models:        splitCSV(*models),
			Tools:         splitCSV(*tools),
			ContextWindow: *context,
			Concurrency:   *concurrency,
			TTL:           *ttl,
			Reason:        *reason,
		}
	}

	result, err := a.engine.Simulate(req)
	if err != nil {
		return err
	}
	path := *out
	if path == "" {
		path = report.DefaultPath(a.engine.StoreRoot(), result.ID)
	}
	if err := report.WriteFile(path, result, cat); err != nil {
		return err
	}

	fmt.Printf("模拟完成: %s（%s）\n", result.ID, opName(result.Operation))
	fmt.Printf("  状态: %s | 生产权益未修改: %v\n", result.Status, !result.ProductionTouched)
	fmt.Printf("  上下文: %d → %d | 并发: %d → %d\n",
		result.Diff.ContextBefore, result.Diff.ContextAfter,
		result.Diff.ConcurrencyBefore, result.Diff.ConcurrencyAfter)
	fmt.Printf("  模型新增 %d / 移除 %d，工具新增 %d / 移除 %d，运行中任务影响 %d 条\n",
		len(result.Diff.ModelsAdded), len(result.Diff.ModelsRemoved),
		len(result.Diff.ToolsAdded), len(result.Diff.ToolsRemoved), len(result.TaskImpacts))
	fmt.Printf("  模拟结果 JSON: %s\n", a.engine.StoreRoot()+"/simulations/"+result.ID+".json")
	fmt.Printf("  模拟页 HTML:   %s\n", path)
	return nil
}

func splitCSV(input string) []string {
	if strings.TrimSpace(input) == "" {
		return []string{}
	}
	parts := strings.Split(input, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func opName(op domain.Operation) string {
	switch op {
	case domain.OpUpgrade:
		return "升级"
	case domain.OpDowngrade:
		return "降级"
	case domain.OpDeactivate:
		return "停用"
	case domain.OpTempAuth:
		return "临时授权"
	default:
		return string(op)
	}
}
