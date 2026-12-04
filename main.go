// Command usageforecast is the AI usage prediction page backend. It forecasts
// next-cycle token / tool-call / cache costs by feature x model x context
// tier using only the Go 1.24 standard library, keeps manual price and budget
// inputs in JSON files, versions manual price/traffic changes, reconciles
// backfilled actuals via deviation-only updates, and serves an HTML page
// rendered from the forecast result.
package main

import (
	"fmt"
	"os"
)

func usage() {
	fmt.Fprint(os.Stderr, `AI 用量预测页（Go 1.24 标准库，无第三方依赖）

用法:
  usageforecast run              一键演示：mock 历史+回填实际值 → 版本化调价/调流量
                                 → 上期预测 → 回填偏差 → 本期预测 → data/page.html
  usageforecast mock             生成本地确定性 mock：data/history.json 与 data/actuals/2026-11.json
  usageforecast forecast         构建下一周期预测 -> data/result.json + 快照 + data/page.html
  usageforecast backfill         导入实际账单 JSON，仅追加偏差与修正因子（不改原预测）
  usageforecast verify           用当前价格本复算全部成本恒等式与区间单调性
  usageforecast price list       查看当前价格版本与价格卡
  usageforecast price history    查看保留的人工价格版本
  usageforecast price adjust     用新价格本 JSON 追加一个价格版本（--file/--operator/--reason）
  usageforecast traffic list     查看人工流量调整版本
  usageforecast traffic adjust   追加流量调整版本（--scope all|feature:<id>|model:<id>|slice:<key> --factor 1.12）
  usageforecast budget show      查看 config/budgets.json 人工预算区间
  usageforecast page             从 data/result.json 重新渲染 data/page.html
  usageforecast serve [addr]     启动页面与 JSON API（默认 :8080）
  usageforecast help             显示本帮助

通用参数:
  -dir    运行时数据目录（默认 data）
  -config 人工配置目录（默认 config，含 prices.json / budgets.json）
  -seed   mock 随机种子（默认 42）

说明: 预测结果仅用于预算与敏感度分析，不能替代真实账单。
`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "run":
		err = cmdRun(args)
	case "mock":
		err = cmdMock(args)
	case "forecast":
		err = cmdForecast(args)
	case "backfill":
		err = cmdBackfill(args)
	case "verify":
		err = cmdVerify(args)
	case "price":
		err = cmdPrice(args)
	case "traffic":
		err = cmdTraffic(args)
	case "budget":
		err = cmdBudget(args)
	case "page":
		err = cmdPage(args)
	case "serve":
		err = cmdServe(args)
	case "-h", "--help", "help":
		usage()
		return
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}
