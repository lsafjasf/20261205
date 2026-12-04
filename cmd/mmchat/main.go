// Command mmchat runs the local multimodal-chat demo and optionally serves
// the conversation page. Everything (attachment parsing included) is mocked
// locally and only the Go 1.24 standard library is used.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"multimodalchat/internal/app"
	"multimodalchat/internal/attachment"
	"multimodalchat/internal/engine"
	"multimodalchat/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address for serve mode")
	dataDir := flag.String("data", "runtime", "directory for JSON archives")
	mode := flag.String("mode", "demo", "demo | serve | both")
	flag.Parse()

	bundle, err := app.Build(*dataDir, 40*time.Millisecond)
	if err != nil {
		log.Fatalf("build app: %v", err)
	}

	switch *mode {
	case "demo", "both":
		runDemo(bundle)
	}
	switch *mode {
	case "serve", "both":
		serve(bundle, *addr)
	}
	if *mode == "demo" {
		printArchivePaths(bundle)
	}
}

func serve(bundle *app.Bundle, addr string) {
	handler := server.New(bundle.Engine)
	log.Printf("conversation page: http://localhost%s/", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}

func printArchivePaths(bundle *app.Bundle) {
	fmt.Printf("\nJSON 留档:\n  失败附件: %s\n  去重记录: %s\n",
		bundle.Engine.FailureArchive().Path(),
		bundle.Engine.DedupArchive().Path())
}

func runDemo(bundle *app.Bundle) {
	ctx := context.Background()
	eng := bundle.Engine

	// Message 1: healthy attachment + flaky attachment (fails once, recovers
	// on the partial retry) + permanently broken attachment.
	doc := attachment.New("att-1", "report.pdf", "pdf", []byte("quarterly report body"), time.Now())
	flaky := attachment.New("att-2", "chart.png", "image", []byte("PNG-bytes-flaky"), time.Now())
	broken := attachment.New("att-3", "broken.zip", "archive", []byte("corrupt-zip"), time.Now())
	bundle.Parser.SetMode(flaky.ID, attachment.ModeFlaky)
	bundle.Parser.SetMode(broken.ID, attachment.ModeBroken)

	msg1 := eng.Send(ctx, engine.SendInput{
		Text: "第一条消息：请总结附件", Attachments: []*attachment.Attachment{doc, flaky, broken},
	})
	eng.WaitIdle()
	printState(bundle, "首次发送完成", msg1)

	// Retry only the failed fragments. The flaky one recovers; the broken one
	// stays failed. Re-uploading identical content merges into the fragment.
	reupload := attachment.New("att-3r", "broken.zip", "archive", []byte("corrupt-zip"), time.Now())
	report, err := eng.Retry(ctx, msg1, reupload)
	if err != nil {
		log.Fatal(err)
	}
	eng.WaitIdle()
	fmt.Printf("\n部分重试结果: 重试=%d 恢复=%d 合并重复=%d 仍失败=%d\n",
		report.Retried, report.Recovered, report.Merged, report.StillBad)
	printState(bundle, "部分重试完成", msg1)

	// Message 2 reuses earlier content: dedup must stop duplicate context.
	dupDoc := attachment.New("att-4", "report-copy.pdf", "pdf", []byte("quarterly report body"), time.Now())
	msg2 := eng.Send(ctx, engine.SendInput{
		Text: "第二条消息带了重复附件", Attachments: []*attachment.Attachment{dupDoc},
	})
	eng.WaitIdle()
	printState(bundle, "重复附件消息完成", msg2)

	// Tool results enter the same ordered stream as text and attachments.
	if err := eng.AddToolResult(msg2, "search.kb(\"quarterly\")", "命中知识库条目 3 条"); err != nil {
		log.Fatal(err)
	}
	printState(bundle, "工具结果到达后", msg2)
}

func printState(bundle *app.Bundle, title, msgID string) {
	fmt.Printf("\n== %s (%s) ==\n", title, msgID)
	for _, msg := range bundle.Engine.Views() {
		if msg.ID != msgID {
			continue
		}
		fmt.Printf("消息状态: %s\n", msg.Status)
		for _, part := range msg.Parts {
			switch part.Kind {
			case "text":
				fmt.Printf("  [text] %s\n", part.Text)
			case "attachment":
				fmt.Printf("  [attachment] %-12s %-10s attempts=%d %s\n",
					part.Attachment.Name, part.Attachment.Status,
					part.Attachment.Attempts, part.Attachment.Error)
			case "tool-result":
				fmt.Printf("  [tool] %s -> %s\n", part.ToolCall, part.ToolOutput)
			}
		}
	}
}
