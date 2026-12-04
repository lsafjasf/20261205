package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"capacityplanner/internal/domain"
	"capacityplanner/internal/planner"
	"capacityplanner/internal/report"
	"capacityplanner/internal/store"
)

func buildPlan(c *commonFlags) (string, error) {
	forecastDoc, err := store.LoadForecast(c.dir)
	if err != nil {
		return "", fmt.Errorf("加载预测失败，请先执行 forecast: %w", err)
	}
	locks, err := store.LoadLocks(c.dir)
	if err != nil {
		return "", err
	}
	plan := planner.Build(forecastDoc, c.quota(), locks, time.Now().UTC())

	planPath := filepath.Join(c.dir, planFile)
	if err := writeJSONFile(planPath, plan); err != nil {
		return "", err
	}
	pagePath := filepath.Join(c.dir, pageFile)
	f, err := os.Create(pagePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := report.Render(f, plan); err != nil {
		return "", err
	}

	lockBuckets, maxTier, maxUtil := 0, 0, 0.0
	for _, b := range plan.Buckets {
		if b.CapacitySource == "lock" {
			lockBuckets++
		}
		if b.DegradationTier > maxTier {
			maxTier = b.DegradationTier
		}
		if b.MaxUtilization > maxUtil {
			maxUtil = b.MaxUtilization
		}
	}
	fmt.Printf("规划完成: %s + %s（锁定桶 %d 个，最高降级 L%d，峰值利用率 %.1f%%）\n",
		planPath, pagePath, lockBuckets, maxTier, maxUtil*100)
	return planPath, nil
}

func cmdPlan(args []string) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	_, err := buildPlan(c)
	return err
}

func cmdSnapshot(args []string) error {
	fs := flag.NewFlagSet("snapshot", flag.ContinueOnError)
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")

	var plan domain.PlanDocument
	planPath := filepath.Join(c.dir, planFile)
	if err := readJSONFile(planPath, &plan); err != nil {
		return fmt.Errorf("加载规划结果失败，请先执行 plan: %w", err)
	}
	snapDir, err := store.Snapshot(c.dir, stamp, planFile, plan)
	if err != nil {
		return err
	}
	fmt.Printf("容量快照已保存: %s\n", snapDir)
	return nil
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := cmdMock(args); err != nil {
		return err
	}
	if err := cmdForecast(args); err != nil {
		return err
	}
	_, err := buildPlan(c)
	return err
}
