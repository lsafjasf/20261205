package main

import (
	"log"
	"net/http"
	"os"

	"reviewqueue/internal/review"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	reasons, err := review.LoadRetryReasons("config/retry_reasons.json")
	if err != nil {
		log.Fatalf("加载重试原因: %v", err)
	}
	fixes, err := review.LoadFixConfigs("config/fix_configs.json")
	if err != nil {
		log.Fatalf("加载修复配置: %v", err)
	}
	suggestions, err := review.LoadSuggestions("mock/recovery_suggestions.json")
	if err != nil {
		log.Fatalf("加载恢复建议 mock: %v", err)
	}

	srv := review.NewServer(review.NewQueue(), reasons, fixes, suggestions)
	log.Printf("复核队列服务监听 %s", addr)
	log.Fatal(http.ListenAndServe(addr, srv.Handler()))
}
