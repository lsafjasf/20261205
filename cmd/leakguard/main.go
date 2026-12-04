package main

import (
	"flag"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"leakguard/internal/leak"
	"leakguard/internal/mock"
	"leakguard/internal/repair"
	"leakguard/internal/server"
	"leakguard/internal/store"
	"leakguard/web"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	dataDir := flag.String("data", envOr("DATA_DIR", "data"), "data directory for JSON snapshots")
	flag.Parse()

	absData, err := filepath.Abs(*dataDir)
	if err != nil {
		log.Fatalf("resolve data dir: %v", err)
	}

	st, err := store.New(absData)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	detector := leak.NewDetector(mock.ReferenceTexts)
	model := mock.NewModel()
	repairService := repair.NewService(detector, model, st)

	pages, err := template.ParseFS(web.Templates, "templates/*.html")
	if err != nil {
		log.Fatalf("parse templates: %v", err)
	}

	app := &server.App{
		Detector: detector,
		Model:    model,
		Store:    st,
		Repair:   repairService,
		Pages:    pages,
	}
	mux := http.NewServeMux()
	app.Routes(mux)

	log.Printf("LeakGuard listening on %s (data=%s)", *addr, absData)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
