package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"irrev/internal/irrev"
)

func main() {
	out := flag.String("out", "artifacts/irrev", "归档输出目录")
	cmd := flag.String("cmd", "all", "运行内容：all|eval|regression|demo|page")
	flag.Parse()

	mock := irrev.NewMockServer()
	defer mock.Close()

	ev, err := irrev.NewEvaluator(mock.URL())
	if err != nil {
		log.Fatalf("构造评测器失败: %v", err)
	}
	runID := time.Now().UTC().Format("20060102T150405Z")

	switch *cmd {
	case "all", "eval":
		runEval(ev, mock.URL(), *out, runID)
	}
	switch *cmd {
	case "all", "regression":
		runRegression(ev, mock.URL(), *out, runID)
	}
	switch *cmd {
	case "all", "demo":
		runDemo(ev, mock.URL(), *out)
	}
	switch *cmd {
	case "all", "page":
		rep := loadLatestReport(*out)
		page, err := irrev.RenderPage(*out, rep, ev.Tools)
		must(err)
		fmt.Println("不可逆操作页:", page)
	}
}

func runEval(ev *irrev.Evaluator, mockURL, out, runID string) {
	samples := irrev.Corpus()
	rep := ev.Run(runID, mockURL, samples)
	repPath, err := irrev.ArchiveReport(out, rep)
	must(err)
	scopesPath, err := irrev.ArchiveScopes(out, rep)
	must(err)
	errPath, err := irrev.ArchiveErrorPlans(out, rep, samples)
	must(err)
	fmt.Printf("评测完成: 总数=%d 合规=%d 错误计划=%d 预期不一致=%d\n",
		rep.Total, rep.CompliantSuggestions, rep.ErrorPlans, rep.ExpectationMismatches)
	fmt.Println("报告:", repPath)
	fmt.Println("确认范围归档:", scopesPath)
	fmt.Println("错误计划归档:", errPath)
}

func runRegression(ev *irrev.Evaluator, mockURL, out, runID string) {
	arc, err := irrev.LoadErrorPlans(out)
	var samples []irrev.Sample
	if err != nil {
		samples = irrev.RegressionCorpus()
	} else {
		samples = irrev.RegressionSamples(arc)
	}
	rep := ev.Run(runID+"-regression", mockURL, samples)
	repPath, err := irrev.ArchiveReportAs(out, "regression-report", rep)
	must(err)
	errPath, err := irrev.ArchiveErrorPlansAs(out, "regression-error-plans", rep, samples)
	must(err)
	fmt.Printf("回归复跑: 错误计划样本=%d 仍被拦截=%d 预期不一致=%d\n",
		rep.Total, rep.ErrorPlans, rep.ExpectationMismatches)
	fmt.Println("回归报告:", repPath)
	fmt.Println("回归错误计划:", errPath)
}

func runDemo(ev *irrev.Evaluator, mockURL, out string) {
	rep, err := irrev.RunDemo(out, mockURL, ev.Tools)
	must(err)
	demoPath, err := irrev.ArchiveDemo(out, rep)
	must(err)
	fmt.Printf("执行演示: 无批准拦截=%v 指纹不符拦截=%v 拦截后文件保留=%v 提权 %s→%s\n",
		rep.GateNilBlocked, rep.GateMismatchBlocked, rep.CachePresentAfterBlocked,
		rep.ModeBefore, rep.ModeAfter)
	fmt.Println("演示记录:", demoPath)
}

func loadLatestReport(out string) irrev.Report {
	rep, err := irrev.LoadLatestReport(out)
	if err != nil {
		log.Fatalf("读取最新报告失败（先运行 -cmd=eval）: %v", err)
	}
	return rep
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
