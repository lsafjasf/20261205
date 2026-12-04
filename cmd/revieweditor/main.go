// Command revieweditor runs the model-review rule editor: a standard-library
// HTTP server with JSON persistence and a local mock scoring-candidate engine.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"revieweditor/internal/bootstrap"
	"revieweditor/internal/server"
	"revieweditor/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataPath := flag.String("data", "data/review.json", "JSON persistence file")
	flag.Parse()

	st, err := store.Load(*dataPath)
	if err != nil {
		log.Fatalf("load data: %v", err)
	}
	if err := bootstrap.Seed(st, time.Now()); err != nil {
		log.Fatalf("seed data: %v", err)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(st).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("评审规则编辑器已启动: http://localhost%s (数据文件 %s)", *addr, *dataPath)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}
