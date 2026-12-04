package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"time"

	"capacityplanner/internal/forecast"
	"capacityplanner/internal/mock"
	"capacityplanner/internal/store"
)

func cmdMock(args []string) error {
	fs := flag.NewFlagSet("mock", flag.ContinueOnError)
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	start := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	samples, injected := mock.Generate(mock.Config{
		Start:        start,
		Buckets:      c.buckets,
		Bucket:       bucketDuration(),
		Period:       c.period,
		Seed:         c.seed,
		AnomalyCount: 12,
	})
	path := filepath.Join(c.dir, samplesFile)
	if err := writeJSONFile(path, samples); err != nil {
		return err
	}
	fmt.Printf("mock 完成: %d 个历史桶 -> %s（注入异常事件 %d 个）\n",
		len(samples), path, len(injected))
	return nil
}

func cmdForecast(args []string) error {
	fs := flag.NewFlagSet("forecast", flag.ContinueOnError)
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	samples, err := loadSamples(c.dir)
	if err != nil {
		return fmt.Errorf("加载样本失败，请先执行 mock: %w", err)
	}
	doc := forecast.Build(samples, c.period, c.horizon, bucketDuration(), time.Now().UTC())
	if err := store.SaveForecast(c.dir, doc); err != nil {
		return err
	}
	fmt.Printf("预测完成: %d 个未来桶 -> %s（检测异常 %d 个）\n",
		c.horizon, filepath.Join(c.dir, store.ForecastFile), len(doc.Anomalies))
	return nil
}
