// Command capacityplanner forecasts model capacity from local mock telemetry,
// keeps manual locks and forecasts in separate JSON files, and renders an
// HTML planning page plus timestamped snapshots. Standard library only.
package main

import (
	"fmt"
	"os"
)

func usage() {
	fmt.Fprint(os.Stderr, `容量规划器（Go 1.24 标准库）

用法:
  capacityplanner mock          生成本地 mock 历史样本 -> data/samples.json
  capacityplanner forecast      季节分解 + 异常检测 + 未来预测 -> data/forecasts.json
  capacityplanner lock ...      人工锁定容量 -> data/locks.json（与预测分开维护）
  capacityplanner unlock <id>   删除指定人工锁定
  capacityplanner locks         列出现有人工锁定
  capacityplanner plan          生成容量规划 -> data/plan.json 与 planning.html
  capacityplanner snapshot      保存容量快照到 data/snapshots/<时间戳>/
  capacityplanner run           一键执行 mock -> forecast -> plan -> 页面
  capacityplanner serve [addr]  启动 HTTP 服务，页面由规划结果实时渲染

通用参数（通过 flag 传入）:
  -dir        数据目录（默认 data）
  -seed       mock 随机种子（默认 42）
  -buckets    历史桶数（默认 336，即 14 天小时桶）
  -horizon    预测桶数（默认 48）
  -period     季节周期，单位桶（默认 24）
  -rpm/-tpm/-concur  模型硬配额（默认 90000 / 6000000 / 600）
`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "mock":
		err = cmdMock(args)
	case "forecast":
		err = cmdForecast(args)
	case "lock":
		err = cmdLock(args)
	case "unlock":
		err = cmdUnlock(args)
	case "locks":
		err = cmdLocks(args)
	case "plan":
		err = cmdPlan(args)
	case "snapshot":
		err = cmdSnapshot(args)
	case "run":
		err = cmdRun(args)
	case "serve":
		err = cmdServe(args)
	case "-h", "--help", "help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}
