package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"audit-export/internal/demo"
	"audit-export/internal/verify"
)

func runDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	dataDir := fs.String("data-dir", "artifacts/audit", "directory for generated JSON/HTML artefacts")
	configDir := fs.String("config-dir", "configs", "policy config directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	summary, err := demo.Run(ctx, demo.Options{DataDir: *dataDir, ConfigDir: *configDir})
	printDemoSummary(summary)
	if err != nil {
		return err
	}
	fmt.Println(verify.Format(summary.Verify))
	fmt.Println("演示完成：所有 JSON 产物已留存于", *dataDir)
	return nil
}

func printDemoSummary(s *demo.Summary) {
	if s == nil {
		return
	}
	fmt.Println("============================================================")
	fmt.Println(" 操作审计导出 · 端到端演示")
	fmt.Println("============================================================")
	fmt.Printf("数据目录:        %s\n", s.DataDir)
	fmt.Printf("本地 mock 服务:  %s（拉取异常样例 %d 条）\n", s.MockURL, s.MockSamples)
	fmt.Printf("初始事件:        %d（4 条调用链，四类事件）\n", s.InitialEvents)
	fmt.Printf("导出期间注入:    %d（chain-req-1005，快照后到达）\n", s.InjectedEvents)
	fmt.Printf("最终事件数:      %d（含删除处置权限事件）\n", s.FinalEvents)
	fmt.Println("------------------------------------------------------------")
	fmt.Println("导出版本（增量范围）:")
	for _, v := range s.Versions {
		base := ""
		if v.Range.BaseVersion > 0 {
			base = fmt.Sprintf(" base=v%d", v.Range.BaseVersion)
		}
		fmt.Printf("  %s v%d %-11s seq=(%d,%d] 事件=%d 链=%d 脱敏=%d处 关联组=%d%s\n",
			v.ExportID, v.Version, v.Mode, v.Range.AfterSeq, v.Range.ThroughSeq,
			v.Range.EventCount, v.ChainCount, v.MaskedOccurrences, v.CorrelationKeys, base)
		if v.HTMLPage != "" {
			fmt.Printf("    审计回执页: %s\n", v.HTMLPage)
		}
	}
	fmt.Println("------------------------------------------------------------")
	fmt.Println("删除请求:")
	for _, d := range s.Deletions {
		if d.Status == "applied" {
			paths := ""
			for _, rf := range d.RemovedFields {
				paths += fmt.Sprintf("%s×%d ", rf.Path, rf.Occurrences)
			}
			fmt.Printf("  [applied ] %s target=%s/%s 影响事件=%d 移除字段: %s\n",
				d.DeletionID, d.Target.Type, d.Target.ID, d.EventsAffected, paths)
		} else {
			fmt.Printf("  [rejected] %s target=%s/%s 拒绝字段=%v（数据零改动）\n",
				d.DeletionID, d.Target.Type, d.Target.ID, d.RejectedFields)
		}
	}
	fmt.Println("------------------------------------------------------------")
	fmt.Println("留存产物:")
	for _, p := range s.Artifacts {
		fmt.Printf("  - %s\n", p)
	}
	fmt.Println("------------------------------------------------------------")
	for _, n := range s.Notes {
		fmt.Printf("* %s\n", n)
	}
	fmt.Println("============================================================")
}
