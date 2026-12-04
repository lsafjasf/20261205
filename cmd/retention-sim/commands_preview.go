package main

import (
	"fmt"
	"os"
	"time"

	"retention-sim/internal/page"
	"retention-sim/internal/retention"
	"retention-sim/internal/store"
)

func runPreview(args []string) error {
	flags := newFlagSet("preview")
	statePath := flags.String("state", "retention-state.json", "模拟状态 JSON 路径")
	nowValue := flags.String("now", "", "模拟时点（RFC3339）")
	out := flags.String("out", "retention-schedule.json", "预览 JSON 输出路径，- 表示 stdout")
	pagePath := flags.String("page", "", "同时生成策略页 HTML 路径")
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
	report, err := retention.BuildPreview(state, state.Policy, now, now, filter)
	if err != nil {
		return err
	}
	if err := writeJSONOutput(*out, report); err != nil {
		return err
	}
	if *pagePath != "" {
		if err := renderPolicyPage(*pagePath, state, now); err != nil {
			return err
		}
	}
	if *out == "-" {
		if *pagePath != "" {
			fmt.Fprintf(os.Stderr, "策略页已生成: %s\n", *pagePath)
		}
		return nil
	}
	fmt.Printf("预览 JSON 已生成: %s\n", *out)
	if *pagePath != "" {
		fmt.Printf("策略页已生成: %s\n", *pagePath)
	}
	printCounts("预览", report.Summary)
	return nil
}

func runPage(args []string) error {
	flags := newFlagSet("page")
	statePath := flags.String("state", "retention-state.json", "模拟状态 JSON 路径")
	nowValue := flags.String("now", "", "模拟时点（RFC3339）")
	out := flags.String("out", "policy-page.html", "策略页 HTML 输出路径")
	if err := flags.Parse(args); err != nil {
		return err
	}
	now, err := parseClock(*nowValue)
	if err != nil {
		return err
	}
	state, err := store.LoadState(*statePath)
	if err != nil {
		return err
	}
	if err := renderPolicyPage(*out, state, now); err != nil {
		return err
	}
	report, err := retention.BuildPreview(state, state.Policy, now, now, retention.Filter{})
	if err != nil {
		return err
	}
	fmt.Printf("策略页已生成: %s\n", *out)
	printCounts("当前策略", report.Summary)
	return nil
}

func renderPolicyPage(path string, state *retention.State, now time.Time) error {
	report, err := retention.BuildPreview(state, state.Policy, now, now, retention.Filter{})
	if err != nil {
		return err
	}
	html, err := page.Render(report, state.Policy, state.PolicyHistory)
	if err != nil {
		return err
	}
	return store.WriteHTML(path, html)
}
