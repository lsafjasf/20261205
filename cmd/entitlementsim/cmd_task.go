package main

import (
	"flag"
	"fmt"
)

func cmdTask(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("task 需要子命令: start|complete")
	}
	switch args[0] {
	case "start":
		return cmdTaskStart(a, args[1:])
	case "complete":
		return cmdTaskComplete(a, args[1:])
	default:
		return fmt.Errorf("未知 task 子命令: %s", args[0])
	}
}

func cmdTaskStart(a *app, args []string) error {
	fs := flag.NewFlagSet("task start", flag.ContinueOnError)
	accountID := fs.String("account", "acct-demo", "账户 ID")
	modelID := fs.String("model", "", "模型 ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *modelID == "" {
		return fmt.Errorf("请通过 -model 指定模型 ID")
	}
	task, snapshot, err := a.tasks.StartTask(*accountID, *modelID)
	if err != nil {
		return err
	}
	fmt.Printf("任务已启动: %s\n", task.ID)
	fmt.Printf("  模型: %s | 状态: %s\n", task.ModelID, task.Status)
	fmt.Printf("  启动快照已固化: %s\n", snapshot.ID)
	fmt.Printf("  快照锁定权益: 上下文 %d / 并发 %d / 工具 %v\n",
		snapshot.Entitlements.ContextWindow, snapshot.Entitlements.Concurrency, snapshot.Entitlements.Tools)
	return nil
}

func cmdTaskComplete(a *app, args []string) error {
	fs := flag.NewFlagSet("task complete", flag.ContinueOnError)
	id := fs.String("id", "", "任务 ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id == "" {
		return fmt.Errorf("请通过 -id 指定任务 ID")
	}
	task, err := a.tasks.CompleteTask(*id)
	if err != nil {
		return err
	}
	fmt.Printf("任务 %s 已完成，完成时间 %s\n", task.ID, task.CompletedAt.Format("2006-01-02 15:04:05"))
	return nil
}
