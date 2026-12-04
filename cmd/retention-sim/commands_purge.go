package main

import (
	"fmt"
	"os"

	"retention-sim/internal/retention"
	"retention-sim/internal/store"
)

func runPurge(args []string) error {
	flags := newFlagSet("purge")
	statePath := flags.String("state", "retention-state.json", "模拟状态 JSON 路径")
	nowValue := flags.String("now", "", "清除模拟时点（RFC3339）")
	out := flags.String("out", "purge-scope-sample.json", "清除范围样例 JSON 输出路径，- 表示 stdout")
	execute := flags.Bool("execute", false, "真正写入不可变清除账本；默认只生成范围样例")
	includePending := flags.Bool("include-pending", false, "把恢复窗口内对象也纳入清除范围")
	force := flags.Bool("force", false, "强制纳入全部未清除对象（包含生效中）")
	filters := filterFlags{}
	filters.attach(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	now, err := parseClock(*nowValue)
	if err != nil {
		return err
	}
	filter, err := filters.build()
	if err != nil {
		return err
	}
	state, err := store.LoadState(*statePath)
	if err != nil {
		return err
	}
	report, err := retention.Purge(state, state.Policy, now, now, filter, retention.PurgeOptions{
		Execute:        *execute,
		IncludePending: *includePending,
		Force:          *force,
	})
	if err != nil {
		return err
	}
	if *execute {
		if err := store.SaveState(*statePath, state); err != nil {
			return err
		}
	}
	if err := writeJSONOutput(*out, report); err != nil {
		return err
	}
	action := "范围样例"
	if *execute {
		action = "已执行清除"
	}
	writer := os.Stdout
	if *out == "-" {
		writer = os.Stderr
	}
	fmt.Fprintf(writer, "%s（mode=%s，%s）已写入: %s\n", action, report.Mode, now.Format("2006-01-02T15:04:05Z07:00"), *out)
	fmt.Fprintf(writer, "清除范围 总数=%d 提示词=%d 附件=%d 摘要=%d 字节=%d\n",
		report.Summary.Total, report.Summary.Prompts, report.Summary.Attachments,
		report.Summary.Summaries, report.Summary.Bytes)
	if *execute {
		fmt.Fprintf(writer, "不可变清除账本对象数=%d\n", len(state.PurgeLedger))
	}
	return nil
}
