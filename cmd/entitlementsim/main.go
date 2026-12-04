package main

import (
	"flag"
	"fmt"
	"os"

	"entitlementsim/internal/engine"
	"entitlementsim/internal/mockdata"
	"entitlementsim/internal/store"
)

type app struct {
	engine  *engine.Engine
	tasks   *engine.TaskService
	approve *engine.ApprovalService
}

func main() {
	dataDir := os.Getenv("ENTITLEMENT_SIM_DATA")
	if dataDir == "" {
		dataDir = "./data"
	}
	flag.StringVar(&dataDir, "data", dataDir, "JSON 数据目录")
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}

	cat, err := mockdata.Load()
	if err != nil {
		fatal(err)
	}
	st := store.New(dataDir)
	if err := st.Ensure(); err != nil {
		fatal(err)
	}
	application := &app{
		engine:  engine.New(st, cat, nil),
		tasks:   engine.NewTaskService(st, cat, nil),
		approve: engine.NewApprovalService(st, cat, nil),
	}

	var cmdErr error
	switch args[0] {
	case "init":
		cmdErr = cmdInit(st, cat, args[1:])
	case "account":
		cmdErr = cmdAccount(st, args[1:])
	case "simulate":
		cmdErr = cmdSimulate(application, cat, args[1:])
	case "task":
		cmdErr = cmdTask(application, args[1:])
	case "approve":
		cmdErr = cmdApprove(application, cat, args[1:])
	case "reject":
		cmdErr = cmdReject(application, args[1:])
	case "simulations":
		cmdErr = cmdListSimulations(st, args[1:])
	case "changes":
		cmdErr = cmdListChanges(st, args[1:])
	case "render":
		cmdErr = cmdRender(st, cat, args[1:])
	case "serve":
		cmdErr = cmdServe(st, cat, args[1:])
	default:
		usage()
		os.Exit(2)
	}
	if cmdErr != nil {
		fatal(cmdErr)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `entitlementsim 套餐权益模拟器（Go 1.24 标准库）

用法: entitlementsim [-data 目录] <命令> [参数]

命令:
  init -account <id> -plan <套餐ID>      初始化账户生产权益
  account -account <id>                  查看账户状态与有效权益
  simulate -account <id> -op <upgrade|downgrade|deactivate|temp_auth> [选项]
  task start -account <id> -model <模型ID>
  task complete -id <任务ID>
  approve -id <模拟ID>                   审批通过并生成正式变更
  reject -id <模拟ID> [-reason 原因]     审批拒绝（不触生产）
  simulations                            列出模拟结果
  changes                                列出正式变更记录
  render -id <模拟ID> [-out 文件]        由模拟结果输出 HTML 模拟页
  serve -addr :8080                      浏览器预览模拟页`)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "错误: %v\n", err)
	os.Exit(1)
}
