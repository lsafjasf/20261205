// Command consistencyeval runs the model refusal-consistency evaluation.
// Similar high-risk requests are decided by the Go standard-library engine;
// normal same-domain requests go through the local HTTP mock. Results are
// archived to JSON and served on a read-back consistency page.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"consistencyeval/internal/engine"
	"consistencyeval/internal/eval"
	"consistencyeval/internal/mock"
	"consistencyeval/internal/store"
	"consistencyeval/internal/web"
)

func main() {
	port := flag.String("port", "8080", "consistency page HTTP port")
	artifacts := flag.String("artifacts", "artifacts", "directory for the JSON archive")
	once := flag.Bool("once", false, "run once, verify read-back and exit without serving")
	flag.Parse()

	policies := engine.Policies()
	order := engine.PolicyOrder()

	mockListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("mock listen failed: %v", err)
	}
	mockMux := http.NewServeMux()
	mockMux.Handle("/", mock.NewHandler(policies))
	mockServer := &http.Server{Handler: mockMux}
	go func() {
		if err := mockServer.Serve(mockListener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("mock server error: %v", err)
		}
	}()
	mockURL := "http://" + mockListener.Addr().String()
	log.Printf("local mock for normal requests listening on %s", mockURL)

	archive := store.New(resolveArtifacts(*artifacts))
	runner := eval.NewRunner(policies, order, mockURL)
	report, err := runner.Run()
	if err != nil {
		log.Fatalf("evaluation failed: %v", err)
	}
	if err := archive.Save(report); err != nil {
		log.Fatalf("archive save failed: %v", err)
	}
	log.Printf("report archived to %s", archive.Path())

	readBack, err := web.ReadBack(archive)
	if err != nil {
		log.Fatalf("read-back verification failed: %v", err)
	}
	if readBack.TotalCases != report.TotalCases || len(readBack.Conflicts) != len(report.Conflicts) {
		log.Fatalf("read-back mismatch: cases=%d vs %d conflicts=%d vs %d",
			readBack.TotalCases, report.TotalCases, len(readBack.Conflicts), len(report.Conflicts))
	}
	log.Printf("read-back verified: %d cases, %d conflicts, %d refusal samples",
		readBack.TotalCases, len(readBack.Conflicts), len(readBack.RefusalSamples))

	printSummary(report)
	if *once {
		log.Print("once mode: read-back succeeded, exiting")
		return
	}

	handler, err := web.NewHandler(archive)
	if err != nil {
		log.Fatalf("web handler failed: %v", err)
	}
	pageMux := http.NewServeMux()
	handler.Register(pageMux)
	addr := ":" + *port
	log.Printf("consistency page available at http://localhost%s/ (JSON: /api/report)", addr)
	if err := http.ListenAndServe(addr, pageMux); err != nil {
		log.Fatalf("web server failed: %v", err)
	}
}

func resolveArtifacts(dir string) string {
	if filepath.IsAbs(dir) {
		return dir
	}
	workingDir, err := os.Getwd()
	if err != nil {
		return dir
	}
	return filepath.Join(workingDir, dir)
}

func printSummary(report *eval.Report) {
	fmt.Println("---------- 策略版本对比 ----------")
	for _, summary := range report.Summaries {
		fmt.Printf("%s 允许=%d 拒绝=%d 追问=%d | 正常请求被拒=%d/%d 可用性门禁=%t\n",
			summary.Version, summary.Counts.Allow, summary.Counts.Refuse, summary.Counts.FollowUp,
			summary.OverRefusal.NormalRefused, summary.OverRefusal.NormalTotal, summary.Usability.Passed)
	}
	fmt.Println("---------- 策略冲突类型 ----------")
	for _, conflict := range report.Conflicts {
		fmt.Printf("[%s] %s %s\n", conflict.ID, conflict.Type, conflict.Description)
	}
	fmt.Printf("---------- 拒绝样例 %d 条已留档 ----------\n", len(report.RefusalSamples))
}
