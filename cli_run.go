package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/mock"
	"usageforecast/internal/pricing"
	"usageforecast/internal/reconcile"
	"usageforecast/internal/store"
	"usageforecast/internal/verify"
)

// cmdRun is the one-click end-to-end demo:
//  1. regenerate deterministic mock history and the previous-cycle actuals
//  2. seed the manual price baseline and append one demo price adjustment
//  3. seed the traffic baseline and append one demo traffic adjustment
//  4. publish a hindcast for the completed cycle (truncated history)
//  5. backfill actuals -> deviation log + correction factors only
//  6. build the next-cycle result with corrections + versions and render page
//
// The data directory is reset so repeated runs stay reproducible; config/ is
// never modified.
func cmdRun(args []string) error {
	fs := newFlagSet("run")
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	fmt.Println("== 1/6 生成本地 mock 历史与上一周期回填实际值 ==")
	if err := os.RemoveAll(c.dir); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(c.dir, store.ResultsDir), 0o755); err != nil {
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
	fmt.Printf("  history=%d 天 × %d 切片；actuals 周期 %s\n", history.Days, len(history.Samples[0].Slices), actuals.CycleID)

	fmt.Println("== 2/6 载入人工价格配置并保留一个调价版本 ==")
	baseBook, err := store.LoadPricesConfig(c.config)
	if err != nil {
		return fmt.Errorf("读取 %s: %w", filepath.Join(c.config, store.PricesConfigFile), err)
	}
	if err := pricing.Validate(baseBook); err != nil {
		return err
	}
	ts := nowUTC().Format(time.RFC3339)
	if _, err := store.AppendPriceVersion(c.dir, domain.PriceVersionRecord{
		Version: baseBook.Version, CreatedAt: ts, Operator: orDefault(baseBook.Operator, "finance-ops"),
		Reason: orDefault(baseBook.Reason, "config/prices.json 人工价格基线"), Source: "config", Book: baseBook,
	}); err != nil {
		return err
	}
	adjusted := cloneBook(baseBook)
	adjusted.Version = "pv-20261205-002"
	adjusted.UpdatedAt = ts
	adjusted.Operator = "finance-ops"
	adjusted.Reason = "DeepSeek 12 月商务协议降价：输入 ¥2.00→¥1.75/1M、输出 ¥8.00→¥7.20/1M（人工调价，保留版本）"
	for i := range adjusted.Models {
		if adjusted.Models[i].ModelID == "deepseek-chat" {
			adjusted.Models[i].InputPer1M = 1.75
			adjusted.Models[i].OutputPer1M = 7.2
		}
	}
	if err := pricing.Validate(adjusted); err != nil {
		return err
	}
	if _, err := store.AppendPriceVersion(c.dir, domain.PriceVersionRecord{
		Version: adjusted.Version, CreatedAt: ts, Operator: adjusted.Operator, Reason: adjusted.Reason,
		Source: "cli-adjust", Book: adjusted,
	}); err != nil {
		return err
	}
	fmt.Printf("  价格版本: %s（基线） -> %s（DeepSeek 降价）\n", baseBook.Version, adjusted.Version)

	fmt.Println("== 3/6 保留人工流量调整版本 ==")
	if _, err := store.AppendTrafficAdjustment(c.dir, domain.TrafficAdjustment{
		VersionID: "tv-baseline", CreatedAt: ts, Operator: "system",
		Reason: "未配置人工流量调整时的基准（系数 1.00×）", Scope: "all", Factor: 1, Source: "baseline",
	}); err != nil {
		return err
	}
	trafficAdj := domain.TrafficAdjustment{
		VersionID: "tv-20261205-001", CreatedAt: ts, Operator: "product-owner",
		Reason: "Agent 工具编排功能灰度上线，人工上调 agent 功能流量 12%",
		Scope:  "feature:agent", Factor: 1.12, CycleID: "2026-12", Source: "cli-adjust",
	}
	if _, err := store.AppendTrafficAdjustment(c.dir, trafficAdj); err != nil {
		return err
	}
	fmt.Printf("  流量版本: tv-baseline -> %s（scope=feature:agent factor=1.12）\n", trafficAdj.VersionID)

	fmt.Println("== 4/6 生成上一周期已发布预测（仅用 2026-11-04 前历史） ==")
	upto := time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)
	hindcast, _, _, err := executeForecast(c, ForecastOptions{
		CycleID: "2026-11", Start: mock.PrevCycleStart, Days: mock.CycleDays, Upto: &upto,
		Output: filepath.Join(store.ResultsDir, "2026-11.forecast.json"),
		RunID:  "forecast-2026-11-published",
	})
	if err != nil {
		return err
	}
	fmt.Printf("  上期预测中心总成本 %s（用于回填对账）\n", reportMoney(hindcast.Totals.Cost.TotalCost.Base))

	fmt.Println("== 5/6 回填实际数据：只追加偏差与修正因子 ==")
	log, err := store.LoadDeviationLog(c.dir)
	if err != nil {
		return err
	}
	batch, corrections, err := reconcile.Apply(hindcast, actuals, "BF-20261205-DEMO", nil, actualsPath, nowUTC())
	if err != nil {
		return err
	}
	log.Batches = append(log.Batches, batch)
	if err := store.SaveDeviationLog(c.dir, log); err != nil {
		return err
	}
	if err := store.SaveCorrections(c.dir, corrections); err != nil {
		return err
	}
	maxAbs := 0.0
	for _, r := range batch.Records {
		if a := abs(r.DeltaPct); a > maxAbs {
			maxAbs = a
		}
	}
	fmt.Printf("  偏差记录 %d 条，最大绝对偏差 %.1f%%，修正切片 %d 个；原预测文件保持不变\n",
		batch.RecordCount, maxAbs*100, len(corrections))

	fmt.Println("== 6/6 构建下一周期预测并渲染页面 ==")
	res, priceLog, trafficLog, err := executeForecast(c, ForecastOptions{
		CycleID:          "2026-12",
		Start:            mock.NextCycleStart,
		Days:             mock.CycleDays,
		Output:           store.ResultFile,
		Snapshot:         true,
		RenderPage:       true,
		ApplyCorrections: true,
		UseTraffic:       true,
		AttachRecon:      true,
		RunID:            "run-20261205-demo",
	})
	if err != nil {
		return err
	}
	if err := verifyResultOrWarn(res); err != nil {
		return err
	}
	fmt.Printf("  本期 %s（%s–%s）中心总成本 %s，区间 %s – %s\n",
		res.CycleID, res.PeriodStart, res.PeriodEnd,
		reportMoney(res.Totals.Cost.TotalCost.Base),
		reportMoney(res.Totals.Cost.TotalCost.Low), reportMoney(res.Totals.Cost.TotalCost.High))
	fmt.Printf("  页面: %s\n", resolveDataPath(c.dir, store.PageFile))
	fmt.Println("\n一键演示完成。启动页面: go run . serve -addr :8080")
	fmt.Println("打开 http://localhost:8080 查看预测页；API: /api/result /api/sensitivity /api/versions /api/deviations")
	_ = priceLog
	_ = trafficLog
	return nil
}

func verifyResultOrWarn(res *domain.Result) error {
	report, err := verify.Check(res)
	if err != nil {
		return fmt.Errorf("内置校验未通过: %w", err)
	}
	fmt.Printf("  内置标准库校验通过（%d 切片成本复算）\n", report.CostChecks)
	return nil
}

func cloneBook(b domain.PriceBook) domain.PriceBook {
	cp := b
	cp.Models = make([]domain.ModelPrice, len(b.Models))
	for i, m := range b.Models {
		mt := m
		mt.ToolPrices = append([]domain.ToolPrice(nil), m.ToolPrices...)
		cp.Models[i] = mt
	}
	return cp
}
