package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"usageforecast/internal/domain"
	"usageforecast/internal/reconcile"
	"usageforecast/internal/store"
)

func cmdBackfill(args []string) error {
	fs := newFlagSet("backfill")
	c := bindCommon(fs)
	file := fs.String("file", filepath.Join(store.ActualsDir, "2026-11.json"), "回填实际账单 JSON 路径（相对数据目录或绝对路径）")
	forecastPath := fs.String("forecast", filepath.Join(store.ResultsDir, "2026-11.forecast.json"), "被对账的已发布预测路径（相对数据目录或绝对路径）")
	batchID := fs.String("batch", "", "批次 ID（默认 BF-时间戳）")
	if err := fs.Parse(args); err != nil {
		return err
	}

	actualsPath := resolveDataPath(c.dir, *file)
	raw, err := os.ReadFile(actualsPath)
	if err != nil {
		return fmt.Errorf("读取回填文件 %s: %w", actualsPath, err)
	}
	var actuals domain.ActualsDoc
	if err := json.Unmarshal(raw, &actuals); err != nil {
		return fmt.Errorf("解析回填 JSON: %w", err)
	}

	fcPath := resolveDataPath(c.dir, *forecastPath)
	fcRaw, err := os.ReadFile(fcPath)
	if err != nil {
		return fmt.Errorf("读取被对账预测 %s: %w（请先运行 run 或用 forecast --out 生成）", fcPath, err)
	}
	var forecast domain.Result
	if err := json.Unmarshal(fcRaw, &forecast); err != nil {
		return fmt.Errorf("解析预测 JSON: %w", err)
	}

	log, err := store.LoadDeviationLog(c.dir)
	if err != nil {
		return err
	}
	corrections, err := store.LoadCorrections(c.dir)
	if err != nil {
		return err
	}
	bid := *batchID
	if bid == "" {
		bid = "BF-" + nowUTC().Format("20060102T150405")
	}
	batch, newCorrections, err := reconcile.Apply(&forecast, actuals, bid, corrections, actualsPath, nowUTC())
	if err != nil {
		return err
	}
	log.Batches = append(log.Batches, batch)
	if err := store.SaveDeviationLog(c.dir, log); err != nil {
		return err
	}
	if err := store.SaveCorrections(c.dir, newCorrections); err != nil {
		return err
	}

	maxAbs := 0.0
	for _, r := range batch.Records {
		if a := abs(r.DeltaPct); a > maxAbs {
			maxAbs = a
		}
	}
	fmt.Printf("回填完成（偏差-only 更新）:\n")
	fmt.Printf("  批次 %s；周期 %s；偏差记录 %d 条；最大绝对偏差 %.1f%%\n", batch.BatchID, batch.CycleID, batch.RecordCount, maxAbs*100)
	fmt.Printf("  偏差日志 -> %s\n", filepath.Join(c.dir, store.DeviationsFile))
	fmt.Printf("  修正因子 -> %s（%d 个切片；原预测文件未改动）\n", filepath.Join(c.dir, store.CorrectionsFile), len(newCorrections))
	fmt.Printf("  下一步: 重新执行 `forecast`，下一周期结果将仅应用这些偏差修正。\n")
	return nil
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
