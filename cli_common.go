package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/pricing"
	"usageforecast/internal/report"
	"usageforecast/internal/store"
)

// commonOpts holds the flags shared by every subcommand.
type commonOpts struct {
	dir    string
	config string
	seed   int
}

func bindCommon(fs *flag.FlagSet) *commonOpts {
	c := &commonOpts{}
	fs.StringVar(&c.dir, "dir", "data", "运行时 JSON 数据目录")
	fs.StringVar(&c.config, "config", "config", "人工配置目录（prices.json / budgets.json）")
	fs.IntVar(&c.seed, "seed", 42, "mock 随机种子")
	return c
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

func nowUTC() time.Time { return time.Now().UTC() }

// ensurePriceBook loads the versioned price log, seeding the shipped config
// baseline as the first retained version when no adjustment exists yet.
func ensurePriceBook(c *commonOpts) (domain.PriceBook, domain.PriceVersionLog, error) {
	log, err := store.LoadPriceVersions(c.dir)
	if err != nil {
		return domain.PriceBook{}, log, err
	}
	if len(log.Versions) > 0 {
		return log.Versions[len(log.Versions)-1].Book, log, nil
	}
	book, err := store.LoadPricesConfig(c.config)
	if err != nil {
		return domain.PriceBook{}, log, fmt.Errorf("读取人工价格配置 %s: %w", filepath.Join(c.config, store.PricesConfigFile), err)
	}
	if err := pricing.Validate(book); err != nil {
		return domain.PriceBook{}, log, err
	}
	rec := domain.PriceVersionRecord{
		Version:   book.Version,
		CreatedAt: nowUTC().Format(time.RFC3339),
		Operator:  orDefault(book.Operator, "finance-ops"),
		Reason:    orDefault(book.Reason, "config/prices.json 人工价格基线"),
		Source:    "config",
		Book:      book,
	}
	log, err = store.AppendPriceVersion(c.dir, rec)
	if err != nil {
		return domain.PriceBook{}, log, err
	}
	return book, log, nil
}

// ensureTrafficBaseline seeds the identity traffic version so the version
// history always has a baseline row.
func ensureTrafficBaseline(c *commonOpts) (domain.TrafficVersionLog, error) {
	log, err := store.LoadTrafficLog(c.dir)
	if err != nil {
		return log, err
	}
	if len(log.Adjustments) > 0 {
		return log, nil
	}
	adj := domain.TrafficAdjustment{
		VersionID: "tv-baseline",
		CreatedAt: nowUTC().Format(time.RFC3339),
		Operator:  "system",
		Reason:    "未配置人工流量调整时的基准（系数 1.00×）",
		Scope:     "all",
		Factor:    1,
		Source:    "baseline",
	}
	return store.AppendTrafficAdjustment(c.dir, adj)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func renderResultPage(c *commonOpts, res *domain.Result, priceLog domain.PriceVersionLog, trafficLog domain.TrafficVersionLog) error {
	html, err := report.RenderBytes(res, priceLog, trafficLog)
	if err != nil {
		return err
	}
	return store.WritePage(c.dir, html)
}

func resolveDataPath(dir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(dir, p)
}

// writeJSONFile is a thin wrapper for CLI-generated documents.
func writeJSONFile(path string, v any) error { return store.WriteJSON(path, v) }
