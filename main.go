// a11yai 是一个演示可访问 AI 输出页面的服务：仅依赖 Go 标准库，
// 通过 SSE 推送流式输出，并把流式更新与工具状态归档为本地 JSON 文件。
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"io/fs"
	"log"
	"net/http"

	"a11yai/internal/archive"
	"a11yai/internal/mock"
	"a11yai/internal/stream"
)

//go:embed all:web
var webFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "本地 mock 数据目录")
	archiveDir := flag.String("archive", "archives", "归档 JSON 文件目录")
	flag.Parse()

	store, err := mock.Load(*dataDir)
	if err != nil {
		log.Fatalf("加载 mock 数据失败: %v", err)
	}

	streamArc, err := archive.New(*archiveDir + "/stream-events.json")
	if err != nil {
		log.Fatalf("初始化流式归档失败: %v", err)
	}
	toolArc, err := archive.New(*archiveDir + "/tool-statuses.json")
	if err != nil {
		log.Fatalf("初始化工具状态归档失败: %v", err)
	}

	mux := http.NewServeMux()
	registerRoutes(mux, store, streamArc, toolArc)

	log.Printf("可访问 AI 输出页面已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}

func registerRoutes(mux *http.ServeMux, store *mock.Store, streamArc, toolArc *archive.Archiver) {
	staticFS, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("内嵌静态资源失败: %v", err)
	}
	mux.Handle("GET /", http.FileServerFS(staticFS))

	mux.HandleFunc("GET /api/citations", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"citations": store.Citations})
	})
	mux.HandleFunc("GET /api/errors", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"waiting": store.Waiting,
			"errors":  store.Errors,
		})
	})

	events := stream.Script(store)
	mux.HandleFunc("GET /api/stream", func(w http.ResponseWriter, r *http.Request) {
		if err := stream.Serve(w, r, events, streamArc, toolArc); err != nil {
			log.Printf("SSE 推送结束: %v", err)
		}
	})

	mux.HandleFunc("GET /api/archive/stream", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, streamArc.Events())
	})
	mux.HandleFunc("GET /api/archive/tools", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, toolArc.Events())
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("写入 JSON 响应失败: %v", err)
	}
}
