// Command hallucination-eval runs evidence-based hallucination evaluation with
// a local mock model and serves the persisted report over HTTP.
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"

	"hallucination-eval/internal/evaluator"
	"hallucination-eval/internal/mock"
	"hallucination-eval/internal/server"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "eval":
		if err := runEval(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "serve":
		if err := runServe(os.Args[2:]); err != nil {
			fatal(err)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func runEval(args []string) error {
	flags := flag.NewFlagSet("eval", flag.ContinueOnError)
	cfg := evaluator.DefaultConfig()
	limit := flags.Int("limit", 0, "仅评测前 N 个样本（0 表示全部，用于演示低置信场景）")
	flags.StringVar(&cfg.OutputPath, "out", cfg.OutputPath, "评测报告 JSON 输出路径")
	flags.IntVar(&cfg.MinPerCategory, "min-per-category", cfg.MinPerCategory, "每类最低样本数")
	flags.IntVar(&cfg.MinTotal, "min-total", cfg.MinTotal, "总最低样本数")
	if err := flags.Parse(args); err != nil {
		return err
	}

	samples := mock.Samples()
	if *limit > 0 && *limit < len(samples) {
		samples = samples[:*limit]
	}
	report, err := evaluator.Run(samples, cfg)
	if err != nil {
		return err
	}

	fmt.Printf("评测完成：%d 个样本，模型调用 %d 次，报告写入 %s\n",
		report.SampleCount, report.Model.Calls, cfg.OutputPath)
	fmt.Printf("总体置信度：%s（低置信=%t）\n", report.Confidence, report.LowConfidence)
	for _, summary := range report.Categories {
		fmt.Printf("- %s: 样本 %d，错误 %d，错误率 %.2f，置信度 %s\n",
			summary.Label, summary.Samples, summary.Errors, summary.ErrorRate, summary.Confidence)
	}
	if report.LowConfidence {
		fmt.Println("低置信原因：")
		for _, reason := range report.LowConfidenceReasons {
			fmt.Println("  * " + reason)
		}
	}
	return nil
}

func runServe(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := flags.String("addr", ":8080", "HTTP 监听地址")
	reportPath := flags.String("report",
		evaluator.DefaultConfig().OutputPath, "评测报告 JSON 路径")
	if err := flags.Parse(args); err != nil {
		return err
	}

	report, err := evaluator.LoadReport(*reportPath)
	if err != nil {
		return fmt.Errorf("请先运行 eval 生成报告: %w", err)
	}
	handler, err := server.New(report)
	if err != nil {
		return err
	}
	fmt.Printf("幻觉评测页面启动：http://localhost%s/ （报告 %s）\n", *addr, *reportPath)
	return http.ListenAndServe(*addr, handler.Handler())
}

func usage() {
	fmt.Fprintln(os.Stderr, "用法: hallucination-eval <eval|serve> [参数]")
	fmt.Fprintln(os.Stderr, "  eval  运行本地 mock 评测并写入 JSON 报告")
	fmt.Fprintln(os.Stderr, "  serve 启动 HTTP 评测页面与 JSON 接口")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
}
