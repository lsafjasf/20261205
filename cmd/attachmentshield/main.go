package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"attachment-shield/internal/app"
	"attachment-shield/internal/mock"
	"attachment-shield/internal/scanner"
	"attachment-shield/internal/store"
	"attachment-shield/webui"
)

func main() {
	address := flag.String("addr", envOr("ADDR", "127.0.0.1:8080"), "HTTP listen address")
	dataDir := flag.String("data", envOr("DATA_DIR", "var"), "directory for quarantine and records.json")
	mockURL := flag.String("mock-url", os.Getenv("MOCK_URL"), "existing local mock base URL; empty starts an in-process local mock")
	flag.Parse()

	scanStore, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open scan store: %v", err)
	}

	localMock := (*mock.LocalServer)(nil)
	mockBaseURL := *mockURL
	if mockBaseURL == "" {
		localMock, err = mock.StartLocal()
		if err != nil {
			log.Fatalf("start local mock: %v", err)
		}
		defer localMock.Close()
		mockBaseURL = localMock.URL
	}
	mockClient := mock.NewClient(mockBaseURL)
	renderer, err := webui.NewRenderer()
	if err != nil {
		log.Fatalf("load templates: %v", err)
	}
	attachmentScanner := scanner.New(mockClient)
	application := app.New(scanStore, attachmentScanner, renderer)

	root := http.NewServeMux()
	root.Handle("/mock/", http.StripPrefix("/mock", mock.Handler()))
	root.Handle("/", application.Handler())

	server := &http.Server{
		Addr:              *address,
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       35 * time.Second,
		WriteTimeout:      35 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-shutdown
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()

	log.Printf("attachment shield listening on http://%s (records: %s, mock: %s)", *address, scanStore.DataPath(), mockBaseURL)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
