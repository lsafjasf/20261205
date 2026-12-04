package main

import (
	"fmt"

	"usageforecast/internal/store"
)

func cmdPage(args []string) error {
	fs := newFlagSet("page")
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	res, err := store.LoadResult(c.dir)
	if err != nil {
		return fmt.Errorf("加载结果失败，请先执行 forecast/run: %w", err)
	}
	priceLog, _ := store.LoadPriceVersions(c.dir)
	trafficLog, _ := store.LoadTrafficLog(c.dir)
	if err := renderResultPage(c, res, priceLog, trafficLog); err != nil {
		return err
	}
	fmt.Printf("页面已渲染: %s（数据源 %s）\n", resolveDataPath(c.dir, store.PageFile), resolveDataPath(c.dir, store.ResultFile))
	return nil
}
