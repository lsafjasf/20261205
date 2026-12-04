package main

import (
	"flag"
	"log"
	"net/http"

	"clarifywizard/internal/server"
	"clarifywizard/internal/store"
	"clarifywizard/internal/wizard"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataFile := flag.String("data", "data/session.json", "会话 JSON 持久化路径")
	batchSize := flag.Int("batch", 3, "每轮最多询问的问题数")
	flag.Parse()

	engine := wizard.NewEngine(wizard.NewMockSuggester(), *batchSize)
	fileStore := store.New(*dataFile)
	handler := server.New(engine, fileStore).Routes()

	log.Printf("澄清向导监听 %s，数据文件 %s", *addr, *dataFile)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
