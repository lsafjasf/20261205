package main

import (
	"flag"
	"log"
	"net/http"

	"meetingnotes/internal/api"
	"meetingnotes/internal/service"
	"meetingnotes/internal/store"
)

func main() {
	address := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data-dir", "data", "directory for persisted meeting JSON files")
	meetingID := flag.String("meeting-id", "demo", "meeting id to bootstrap on startup")
	flag.Parse()

	meetingStore := store.New(*dataDir)
	meetingService := service.New(meetingStore)
	if _, err := meetingService.Bootstrap(*meetingID, "本地 Mock 项目评审会"); err != nil {
		log.Fatalf("bootstrap meeting: %v", err)
	}

	handler := api.NewHandler(meetingService)
	log.Printf("meeting proofreading API listening on %s, data dir %s", *address, *dataDir)
	if err := http.ListenAndServe(*address, handler); err != nil {
		log.Fatalf("http server: %v", err)
	}
}
