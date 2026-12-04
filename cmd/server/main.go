package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"imageannotation/internal/mock"
	"imageannotation/internal/server"
	"imageannotation/internal/service"
	"imageannotation/internal/store"
	"imageannotation/internal/webui"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	dataDir := flag.String("data", envOr("DATA_DIR", "data"), "JSON data directory")
	flag.Parse()

	logger := log.New(os.Stdout, "imageannotation ", log.LstdFlags|log.LUTC)
	st, err := store.Open(*dataDir)
	if err != nil {
		logger.Fatalf("open JSON store: %v", err)
	}
	svc := service.New(st, mock.NewCatalog())
	handler, err := server.New(svc, webui.FS(), logger)
	if err != nil {
		logger.Fatalf("build HTTP handler: %v", err)
	}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Printf("annotation page: %s", displayURL(*addr, "/"))
		logger.Printf("service registry: %s", displayURL(*addr, "/services"))
		logger.Printf("JSON data: %s", *dataDir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	logger.Printf("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Printf("shutdown: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func displayURL(addr, path string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr + path
	}
	return "http://" + addr + path
}
