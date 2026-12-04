package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"retention-sim/internal/retention"
	"retention-sim/internal/store"
)

func runApply(args []string) error {
	flags := newFlagSet("apply")
	statePath := flags.String("state", "retention-state.json", "模拟状态 JSON 路径")
	policyPath := flags.String("policy", "", "策略变更 JSON 路径（必填）")
	nowValue := flags.String("now", "", "策略生效模拟时点（RFC3339）")
	reason := flags.String("reason", "", "变更原因，覆盖 JSON 内的 reason")
	out := flags.String("out", "policy-change.json", "影响报告 JSON 输出路径，- 表示 stdout")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*policyPath) == "" {
		return fmt.Errorf("apply 需要 --policy 参数")
	}
	now, err := parseClock(*nowValue)
	if err != nil {
		return err
	}
	state, err := store.LoadState(*statePath)
	if err != nil {
		return err
	}
	var patch retention.PolicyPatch
	if err := store.ReadJSON(*policyPath, &patch); err != nil {
		return err
	}
	if strings.TrimSpace(*reason) != "" {
		patch.Reason = strings.TrimSpace(*reason)
	}
	next, err := retention.ApplyPatch(state.Policy, patch, now, *reason)
	if err != nil {
		return err
	}
	report, err := retention.ApplyPolicy(state, next, now, *reason)
	if err != nil {
		return err
	}
	if err := store.SaveState(*statePath, state); err != nil {
		return err
	}
	if err := writeJSONOutput(*out, report); err != nil {
		return err
	}
	printChangeReport(changeWriter(*out), report, *out)
	return nil
}

func runRollback(args []string) error {
	flags := newFlagSet("rollback")
	statePath := flags.String("state", "retention-state.json", "模拟状态 JSON 路径")
	revision := flags.Int("revision", 0, "回滚目标策略修订号（必填）")
	nowValue := flags.String("now", "", "回滚模拟时点（RFC3339）")
	out := flags.String("out", "policy-change.json", "影响报告 JSON 输出路径，- 表示 stdout")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *revision <= 0 {
		return fmt.Errorf("rollback 需要 --revision 参数")
	}
	now, err := parseClock(*nowValue)
	if err != nil {
		return err
	}
	state, err := store.LoadState(*statePath)
	if err != nil {
		return err
	}
	report, err := retention.RollbackPolicy(state, *revision, now)
	if err != nil {
		return err
	}
	if err := store.SaveState(*statePath, state); err != nil {
		return err
	}
	if err := writeJSONOutput(*out, report); err != nil {
		return err
	}
	printChangeReport(changeWriter(*out), report, *out)
	return nil
}

func changeWriter(out string) io.Writer {
	if out == "-" {
		return os.Stderr
	}
	return os.Stdout
}

func printChangeReport(writer io.Writer, report retention.ChangeReport, out string) {
	destination := out
	if out == "-" {
		destination = "stdout"
	}
	fmt.Fprintf(writer, "策略 R%d -> R%d（%s），影响报告: %s\n",
		report.OldRevision, report.NewRevision, report.Reason, destination)
	fmt.Fprintf(writer, "受影响对象=%d 提前=%d 延后=%d 仅来源变化=%d；不可变清除=%d，其中策略变化涉及=%d\n",
		report.Summary.Affected, report.Summary.Earlier, report.Summary.Later,
		report.Summary.SourceOnly, report.Summary.ImmutablePurged, report.Summary.ImmutableChanges)
}
