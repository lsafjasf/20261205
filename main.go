package main

import (
	"flag"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "JSON data directory")
	mockPath := flag.String("mock", "mockdata/samples.json", "local mock samples file")
	flag.Parse()

	store := NewStore(*dataDir)
	if err := store.Load(); err != nil {
		log.Fatalf("load data: %v", err)
	}

	// 内容分类样例来自本地 mock。
	samples, err := NewMockSource(*mockPath).Samples()
	if err != nil {
		log.Fatalf("read mock samples: %v", err)
	}
	rules, _ := store.RulesSnapshot()
	store.SeedCases(samples, NewAnalyzer(rules))

	srv, err := NewServer(store)
	if err != nil {
		log.Fatalf("init server: %v", err)
	}
	log.Printf("误报分析服务已启动: http://localhost%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv))
}
