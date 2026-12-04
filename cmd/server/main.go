// Command server 启动安全事件时间线 HTTP 服务。
//
// 仅使用 Go 标准库：net/http 提供路由与服务，html/template 渲染事件页。
// 传入 -snapshot 时不启动监听，而是把指定关联 ID 的事件页导出为静态
// HTML 文件后退出，便于离线归档（页面数据仍完全来自 JSON 存储结果）。
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"secfeed/internal/app"
	"secfeed/internal/web"
)

func main() {
	dataDir := flag.String("data", "data", "JSON 数据目录")
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	snapshotID := flag.String("snapshot", "", "若设置，则导出该关联 ID 的静态事件页后退出")
	snapshotOut := flag.String("out", "artifacts/incident-snapshot.html", "快照输出文件")
	flag.Parse()

	bundle, err := app.Bootstrap(*dataDir)
	if err != nil {
		log.Fatalf("装配失败: %v", err)
	}
	handler, err := web.New(bundle.Pipeline)
	if err != nil {
		log.Fatalf("构建 HTTP Handler 失败: %v", err)
	}

	if *snapshotID != "" {
		if err := writeSnapshot(handler, bundle, *snapshotID, *snapshotOut); err != nil {
			log.Fatalf("导出快照失败: %v", err)
		}
		fmt.Printf("[server] 事件页快照已写入 %s\n", *snapshotOut)
		return
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler.Router(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("[server] 安全事件时间线服务启动: http://localhost%s\n", *addr)
	fmt.Println("[server] 索引页: GET /   事件页示例: GET /incidents/INC-2026-0001")
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("HTTP 服务异常: %v", err)
	}
}

func writeSnapshot(handler *web.Handler, bundle *app.Bundle, correlationID, outPath string) error {
	view, err := bundle.Pipeline.ViewCorrelation(correlationID)
	if err != nil {
		return err
	}
	page, err := handler.RenderIncidentForSnapshot(view)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(outPath, page, 0o644)
}
