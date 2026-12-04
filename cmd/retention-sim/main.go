package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(os.Stdout)
			return
		}
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage(os.Stdout)
		return nil
	}
	switch args[0] {
	case "init":
		return runInit(args[1:])
	case "mock":
		return runMock(args[1:])
	case "preview":
		return runPreview(args[1:])
	case "apply":
		return runApply(args[1:])
	case "rollback":
		return runRollback(args[1:])
	case "purge":
		return runPurge(args[1:])
	case "page":
		return runPage(args[1:])
	case "help", "-h", "--help":
		printUsage(os.Stdout)
		return nil
	default:
		return fmt.Errorf("未知命令 %q", args[0])
	}
}

func printUsage(out *os.File) {
	fmt.Fprintln(out, `敏感对话数据保留策略模拟器（仅 Go 1.24 标准库）

用法:
  retention-sim init      [--state retention-state.json] [--seed RFC3339]
  retention-sim mock      [--out mock-dataset.json] [--seed RFC3339]
  retention-sim preview   [--state retention-state.json] [--now RFC3339]
                          [--out retention-schedule.json] [--page policy-page.html]
                          [--tenant ID] [--user ID] [--feature ID] [--kind prompt|attachment|summary]
  retention-sim apply     --policy change.json [--state retention-state.json] [--now RFC3339]
                          [--reason TEXT] [--out policy-change.json]
  retention-sim rollback  --revision N [--state retention-state.json] [--now RFC3339]
                          [--out policy-change.json]
  retention-sim purge     [--state retention-state.json] [--now RFC3339]
                          [--out purge-scope-sample.json] [--execute]
                          [--include-pending] [--force]
                          [--tenant ID] [--user ID] [--feature ID] [--kind ...]
  retention-sim page      [--state retention-state.json] [--now RFC3339]
                          [--out policy-page.html]

预览输出包含按租户、用户、功能的视图，以及每个对象的删除时间、
恢复窗口、硬清除时间和策略来源。purge 默认只生成范围样例；
带 --execute 才写入不可变清除账本。`)
}
