package main

import (
	"fmt"
	"path/filepath"

	"usageforecast/internal/mock"
	"usageforecast/internal/store"
)

func cmdMock(args []string) error {
	fs := newFlagSet("mock")
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	history := mock.GenerateHistory(c.seed)
	if err := store.SaveHistory(c.dir, history); err != nil {
		return err
	}

	actuals := mock.GenerateActuals(c.seed)
	actualsPath := filepath.Join(c.dir, store.ActualsDir, "2026-11.json")
	if err := writeJSONFile(actualsPath, actuals); err != nil {
		return err
	}

	sliceCount := len(history.Samples[0].Slices)
	fmt.Printf("mock 完成（seed=%d，纯本地确定性数据）:\n", c.seed)
	fmt.Printf("  历史样本: %d 天 × %d 切片 -> %s\n", history.Days, sliceCount, filepath.Join(c.dir, store.HistoryFile))
	fmt.Printf("  回填实际值: 周期 %s（%s–%s）%d 条切片 -> %s\n",
		actuals.CycleID, actuals.PeriodStart, actuals.PeriodEnd, len(actuals.Records), actualsPath)
	scenarios, cv := mock.TrafficScenarios(history, c.seed)
	fmt.Printf("  流量敏感度情景: %d 个（历史日流量变异系数 CV=%.3f）\n", len(scenarios), cv)
	return nil
}
