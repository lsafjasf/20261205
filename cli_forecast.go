package main

import (
	"fmt"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/forecast"
	"usageforecast/internal/mock"
	"usageforecast/internal/reconcile"
	"usageforecast/internal/store"
)

// ForecastOptions parameterises the forecast pipeline for both the CLI
// `forecast` command and the one-click `run` orchestration (which also
// builds a truncated hindcast for the previous cycle).
type ForecastOptions struct {
	CycleID          string
	Start            time.Time
	Days             int
	Upto             *time.Time // truncate history to dates <= Upto (hindcast)
	Output           string     // path relative to data dir; empty = data/result.json
	Snapshot         bool
	RenderPage       bool
	ApplyCorrections bool
	UseTraffic       bool
	AttachRecon      bool
	RunID            string
}

func cmdForecast(args []string) error {
	fs := newFlagSet("forecast")
	c := bindCommon(fs)
	cycleID := fs.String("cycle-id", "", "周期 ID（默认按周期起始日期生成 YYYY-MM）")
	startStr := fs.String("start", "", "周期起始日期 YYYY-MM-DD（默认历史 AsOf 次日）")
	days := fs.Int("days", mock.CycleDays, "预测周期天数")
	uptoStr := fs.String("upto", "", "仅使用该日期（含）之前的历史（用于上期 hindcast）")
	out := fs.String("out", "", "结果输出路径（相对数据目录，默认 result.json）")
	noCorrections := fs.Bool("no-corrections", false, "忽略 data/corrections.json 的偏差修正")
	if err := fs.Parse(args); err != nil {
		return err
	}

	start, err := resolveCycleStart(c, *startStr)
	if err != nil {
		return err
	}
	cid := *cycleID
	if cid == "" {
		cid = start.Format("2006-01")
	}
	var upto *time.Time
	if *uptoStr != "" {
		t, err := time.ParseInLocation("2006-01-02", *uptoStr, time.UTC)
		if err != nil {
			return fmt.Errorf("upto 日期格式应为 YYYY-MM-DD: %w", err)
		}
		upto = &t
	}

	o := ForecastOptions{
		CycleID:          cid,
		Start:            start,
		Days:             *days,
		Upto:             upto,
		Output:           *out,
		Snapshot:         *out == "",
		RenderPage:       *out == "",
		ApplyCorrections: !*noCorrections,
		UseTraffic:       true,
		AttachRecon:      true,
		RunID:            "run-" + nowUTC().Format("20060102T150405"),
	}
	res, priceLog, trafficLog, err := executeForecast(c, o)
	if err != nil {
		return err
	}
	fmt.Printf("预测完成: 周期 %s（%s 起 %d 天）\n", res.CycleID, res.PeriodStart, res.CycleDays)
	fmt.Printf("  总成本区间: %s – %s（中心 %s）\n",
		reportMoney(res.Totals.Cost.TotalCost.Low), reportMoney(res.Totals.Cost.TotalCost.Base), reportMoney(res.Totals.Cost.TotalCost.High))
	fmt.Printf("  价格版本 %s；流量版本 %s；切片 %d 个\n", res.PriceVersion, orDefault(res.TrafficVersion, "baseline"), len(res.Slices))
	if o.RenderPage {
		fmt.Printf("  页面: %s\n", resolveDataPath(c.dir, store.PageFile))
	}
	_ = priceLog
	_ = trafficLog
	return nil
}

func resolveCycleStart(c *commonOpts, startStr string) (time.Time, error) {
	if startStr != "" {
		t, err := time.ParseInLocation("2006-01-02", startStr, time.UTC)
		if err != nil {
			return time.Time{}, fmt.Errorf("start 日期格式应为 YYYY-MM-DD: %w", err)
		}
		return t, nil
	}
	h, err := store.LoadHistory(c.dir)
	if err != nil {
		return time.Time{}, fmt.Errorf("加载历史失败，请先执行 mock: %w", err)
	}
	asOf, err := time.ParseInLocation("2006-01-02", h.AsOf, time.UTC)
	if err != nil {
		return time.Time{}, err
	}
	return asOf.AddDate(0, 0, 1), nil
}

func reportMoney(v float64) string {
	return fmt.Sprintf("¥%.2f", v)
}

// executeForecast runs the full pipeline and persists the result artifact.
func executeForecast(c *commonOpts, o ForecastOptions) (*domain.Result, domain.PriceVersionLog, domain.TrafficVersionLog, error) {
	history, err := store.LoadHistory(c.dir)
	if err != nil {
		return nil, domain.PriceVersionLog{}, domain.TrafficVersionLog{}, fmt.Errorf("加载历史失败，请先执行 mock: %w", err)
	}
	if o.Upto != nil {
		filtered := history.Samples[:0:0]
		for _, d := range history.Samples {
			t, err := time.ParseInLocation("2006-01-02", d.Date, time.UTC)
			if err != nil {
				return nil, domain.PriceVersionLog{}, domain.TrafficVersionLog{}, err
			}
			if !t.After(*o.Upto) {
				filtered = append(filtered, d)
			}
		}
		history.Samples = filtered
		if len(filtered) == 0 {
			return nil, domain.PriceVersionLog{}, domain.TrafficVersionLog{}, fmt.Errorf("upto %s 之前没有历史样本", o.Upto.Format("2006-01-02"))
		}
	}

	book, priceLog, err := ensurePriceBook(c)
	if err != nil {
		return nil, priceLog, domain.TrafficVersionLog{}, err
	}
	budgets, err := store.LoadBudgetsConfig(c.config)
	if err != nil {
		return nil, priceLog, domain.TrafficVersionLog{}, fmt.Errorf("加载预算配置 %s: %w", store.BudgetsConfigFile, err)
	}
	trafficLog, err := ensureTrafficBaseline(c)
	if err != nil {
		return nil, priceLog, trafficLog, err
	}

	var corrections []domain.Correction
	if o.ApplyCorrections {
		corrections, err = store.LoadCorrections(c.dir)
		if err != nil {
			return nil, priceLog, trafficLog, err
		}
	}

	keys := make([]domain.SliceKey, 0, len(history.Samples[0].Slices))
	for _, su := range history.Samples[0].Slices {
		keys = append(keys, su.Key)
	}
	traffic := map[string]forecast.TrafficResolution{}
	trafficVersion := ""
	if o.UseTraffic {
		traffic = forecast.ResolveTraffic(trafficLog, keys)
		trafficVersion = forecast.LatestTrafficVersion(trafficLog)
	}

	scenarios, cv := mock.TrafficScenarios(history, c.seed)
	shock := 0.1
	for _, sc := range scenarios {
		if sc.ID == "mock_shock_up" {
			shock = sc.Multiplier - 1
		}
	}

	var reconSummary *domain.ReconciliationSummary
	if o.AttachRecon {
		log, err := store.LoadDeviationLog(c.dir)
		if err != nil {
			return nil, priceLog, trafficLog, err
		}
		reconSummary = reconcile.Summary(log, corrections, o.ApplyCorrections)
		// Even without corrections yet, show the reconciliation block when a
		// backfill batch exists.
		if len(log.Batches) == 0 {
			reconSummary = nil
		}
	}

	runID := o.RunID
	if runID == "" {
		runID = "run-" + nowUTC().Format("20060102T150405")
	}
	res, err := forecast.Build(forecast.BuildInput{
		RunID:          runID,
		Now:            nowUTC(),
		History:        history,
		CycleID:        o.CycleID,
		CycleStart:     o.Start,
		CycleDays:      o.Days,
		Book:           book,
		Budgets:        budgets,
		Corrections:    corrections,
		Traffic:        traffic,
		Scenarios:      scenarios,
		VolatilityCV:   cv,
		TrafficShock:   shock,
		Reconciliation: reconSummary,
		TrafficVersion: trafficVersion,
	})
	if err != nil {
		return nil, priceLog, trafficLog, err
	}

	outRel := o.Output
	if outRel == "" {
		outRel = store.ResultFile
	}
	outPath := resolveDataPath(c.dir, outRel)
	if err := writeJSONFile(outPath, res); err != nil {
		return nil, priceLog, trafficLog, err
	}
	if o.Snapshot {
		if _, err := store.SaveSnapshot(c.dir, res); err != nil {
			return nil, priceLog, trafficLog, err
		}
	}
	if o.RenderPage {
		if err := renderResultPage(c, res, priceLog, trafficLog); err != nil {
			return nil, priceLog, trafficLog, err
		}
	}
	return res, priceLog, trafficLog, nil
}
