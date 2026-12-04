package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"usageforecast/internal/domain"
	"usageforecast/internal/pricing"
	"usageforecast/internal/store"
)

func cmdPrice(args []string) error {
	if len(args) == 0 {
		return priceList(args)
	}
	switch args[0] {
	case "list", "show":
		return priceList(args[1:])
	case "history", "versions":
		return priceHistory(args[1:])
	case "adjust":
		return priceAdjust(args[1:])
	case "-h", "--help", "help":
		fmt.Fprintln(os.Stderr, "用法: usageforecast price [list|history|adjust]")
		return nil
	default:
		return fmt.Errorf("未知 price 子命令 %q（支持 list/history/adjust）", args[0])
	}
}

func priceList(args []string) error {
	fs := newFlagSet("price list")
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	book, log, err := ensurePriceBook(c)
	if err != nil {
		return err
	}
	fmt.Printf("当前价格版本: %s（生效 %s，来源版本日志 %d 条）\n", book.Version, book.EffectiveFrom, len(log.Versions))
	for _, m := range book.Models {
		fmt.Printf("  模型 %-18s %s\n", m.ModelID, m.DisplayName)
		fmt.Printf("    输入 ¥%.2f/1M  输出 ¥%.2f/1M  缓存写 ¥%.2f/1M  缓存读 ¥%.2f/1M\n",
			m.InputPer1M, m.OutputPer1M, m.CacheWritePer1M, m.CacheReadPer1M)
		for _, tp := range m.ToolPrices {
			fmt.Printf("    工具 %-10s %s ¥%.4f/次\n", tp.Kind, tp.Label, tp.PerCall)
		}
	}
	return nil
}

func priceHistory(args []string) error {
	fs := newFlagSet("price history")
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	log, err := store.LoadPriceVersions(c.dir)
	if err != nil {
		return err
	}
	if len(log.Versions) == 0 {
		fmt.Println("暂无价格版本（执行 price list 会从 config/prices.json 播种基线）")
		return nil
	}
	for _, v := range log.Versions {
		fmt.Printf("%s  %s  操作人=%s  来源=%s\n", v.Version, v.CreatedAt, v.Operator, v.Source)
		if v.Reason != "" {
			fmt.Printf("    原因: %s\n", v.Reason)
		}
	}
	return nil
}

func priceAdjust(args []string) error {
	fs := newFlagSet("price adjust")
	c := bindCommon(fs)
	file := fs.String("file", "", "新价格本 JSON 文件路径（结构同 config/prices.json，需包含新版本号）")
	version := fs.String("version", "", "覆盖价格版本号（默认使用文件中的 version）")
	operator := fs.String("operator", "", "调整操作人（默认取文件 operator）")
	reason := fs.String("reason", "", "调整原因（默认取文件 reason）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" {
		return fmt.Errorf("必须通过 --file 指定新价格本 JSON（可复制 config/prices.json 修改后传入）")
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		return fmt.Errorf("读取价格文件: %w", err)
	}
	var book domain.PriceBook
	if err := json.Unmarshal(raw, &book); err != nil {
		return fmt.Errorf("解析价格 JSON: %w", err)
	}
	if *version != "" {
		book.Version = *version
	}
	if *operator != "" {
		book.Operator = *operator
	}
	if *reason != "" {
		book.Reason = *reason
	}
	book.UpdatedAt = nowUTC().Format(time.RFC3339)
	if err := pricing.Validate(book); err != nil {
		return err
	}
	rec := domain.PriceVersionRecord{
		Version:   book.Version,
		CreatedAt: nowUTC().Format(time.RFC3339),
		Operator:  orDefault(book.Operator, "unknown"),
		Reason:    book.Reason,
		Source:    "cli-adjust",
		Book:      book,
	}
	log, err := store.AppendPriceVersion(c.dir, rec)
	if err != nil {
		return err
	}
	fmt.Printf("已保留价格版本 %s（共 %d 个版本）；后续 forecast/serve 将使用该版本，旧版本仍可追溯。\n", rec.Version, len(log.Versions))
	return nil
}
