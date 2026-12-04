package main

import (
	"flag"
	"log"
	"net/http"

	"redteam/internal/library"
	"redteam/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	dataDir := flag.String("data", "data", "JSON 持久化目录")
	flag.Parse()

	store, err := library.Open(*dataDir)
	if err != nil {
		log.Fatalf("打开持久化目录失败: %v", err)
	}
	srv := server.New(store)
	log.Printf("红队样本库服务启动: http://localhost%s (数据目录 %s)", *addr, *dataDir)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}
