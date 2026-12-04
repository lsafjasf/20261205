// 上下文预算可视化服务：纯 Go 1.24 标准库实现，状态持久化到本地 JSON。
package main

import (
	"contextbudget/internal/budget"
	"contextbudget/internal/server"
	"contextbudget/internal/web"
	"flag"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	statePath := flag.String("state", "data/state.json", "状态 JSON 持久化文件")
	flag.Parse()

	store := budget.NewStore(*statePath)
	srv, err := server.New(store)
	if err != nil {
		log.Fatalf("初始化服务失败: %v", err)
	}
	handler := srv.Handler(web.Handler())
	log.Printf("上下文预算可视化已启动: 监听 %s （状态文件 %s）", *addr, *statePath)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
