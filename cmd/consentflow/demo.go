package main

import (
	"errors"
	"flag"
	"fmt"
	"time"

	"consentflow/internal/service"
)

func runDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	cfg := commonFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, cleanup, err := bootstrap(cfg)
	if err != nil {
		return err
	}
	defer cleanup()

	fixed := time.Date(2026, 12, 5, 2, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		fixed = fixed.Add(time.Minute)
		return fixed
	}
	svc.Now = clock

	const featureID = "insight-briefing"
	const dataTarget = "data.contacts"
	const modelTarget = "model.summary"

	step("1. 首次进入：没有任何真实授权，请求数据被拦截")
	if _, err := svc.ReadData(dataTarget); err != nil {
		printDenied(err)
	}

	step("2. 逐项授权前先看说明页对象数量")
	explanation, err := svc.ExplainFeature(featureID)
	if err != nil {
		return err
	}
	fmt.Printf("说明页列出 %d 个授权对象，教程完成=%v\n",
		len(explanation.Targets), explanation.Tutorial.Completed)

	step("3. 阅读并完成教程：只写教程状态，不产生授权")
	if err := svc.RecordTutorialView(featureID, "page-1"); err != nil {
		return err
	}
	if err := svc.CompleteTutorial(featureID); err != nil {
		return err
	}
	if _, err := svc.ReadData(dataTarget); err != nil {
		printDenied(err)
	}

	step("4. 用户逐项真实授权一个数据对象")
	if err := svc.GrantTarget(dataTarget, "首次使用时勾选同意"); err != nil {
		return err
	}
	result, err := svc.ReadData(dataTarget)
	if err != nil {
		return err
	}
	fmt.Printf("授权后请求通过：%s\n", result.Summary)

	step("5. 未授权的模型能力仍然被拦截（逐项授权相互独立）")
	if _, err := svc.RunModel(modelTarget, "季度复盘很顺利，结果令人满意"); err != nil {
		printDenied(err)
	}
	if err := svc.GrantTarget(modelTarget, "单独勾选模型能力"); err != nil {
		return err
	}
	modelResult, err := svc.RunModel(modelTarget, "季度复盘很顺利，结果令人满意")
	if err != nil {
		return err
	}
	fmt.Printf("模型授权后请求通过：%s\n", modelResult.Summary)

	step("6. 撤销授权：权限变化立即影响下一个新请求")
	if err := svc.RevokeTarget(dataTarget, "在设置中关闭"); err != nil {
		return err
	}
	if _, err := svc.ReadData(dataTarget); err != nil {
		printDenied(err)
	}

	step("7. 稍后设置：记录延迟决定，不附带任何授权")
	if err := svc.DeferTutorial("weather-lens"); err != nil {
		return err
	}
	if _, err := svc.ReadData("data.weather"); err != nil {
		printDenied(err)
	}

	step("8. 落盘结果：教程与授权分属两个 JSON 文件")
	fmt.Printf("- %s/authorizations.json  仅保存真实授权决定\n", cfg.dataDir)
	fmt.Printf("- %s/tutorial-state.json  仅保存教程阅读状态\n", cfg.dataDir)

	return nil
}

func step(title string) {
	fmt.Printf("\n=== %s ===\n", title)
}

func printDenied(err error) {
	var denied *service.DeniedError
	if errors.As(err, &denied) {
		fmt.Printf("已拦截: %s\n", denied.Error())
		return
	}
	fmt.Printf("错误: %v\n", err)
}
