package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"reviewqueue/internal/mock"
	"reviewqueue/internal/service"
	"reviewqueue/internal/store"
	"reviewqueue/internal/web"
)

func main() {
	dataDir := flag.String("data", "data", "数据根目录（seed/state/output/confirmations/receipts）")
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	flag.Parse()

	st := store.New(*dataDir)
	if err := st.EnsureDirs(); err != nil {
		log.Fatalf("初始化目录失败: %v", err)
	}

	repo, err := service.LoadRepository(st.SeedDir())
	if err != nil {
		log.Fatalf("加载种子数据失败: %v", err)
	}
	provider, err := mock.NewProvider(st.SeedDir())
	if err != nil {
		log.Fatalf("加载本地 mock 失败: %v", err)
	}

	svc := service.New(st, provider)
	if _, err := svc.InitQueue(repo); err != nil {
		log.Fatalf("初始化复核队列失败: %v", err)
	}

	handler, err := web.NewHandler(svc, repo)
	if err != nil {
		log.Fatalf("初始化页面失败: %v", err)
	}

	log.Printf("复核队列服务已启动: http://localhost%s（数据目录 %s）", *addr, *dataDir)
	server := &http.Server{Addr: *addr, Handler: handler.Routes()}
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("服务退出: %v", err)
		os.Exit(1)
	}
}
