package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"retirementcalendar/internal/httpapi"
	"retirementcalendar/internal/probe"
	"retirementcalendar/internal/service"
	"retirementcalendar/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	dataDir := flag.String("data", envOr("DATA_DIR", "data"), "persistent data directory")
	probeURL := flag.String("probe-url", os.Getenv("PROBE_URL"), "local capability mock URL (defaults to this server's /mock/probe)")
	flag.Parse()

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen on %s: %v", *addr, err)
	}
	defer listener.Close()

	endpoint := *probeURL
	if endpoint == "" {
		_, port, err := net.SplitHostPort(listener.Addr().String())
		if err != nil {
			log.Fatalf("derive mock address: %v", err)
		}
		endpoint = fmt.Sprintf("http://127.0.0.1:%s/mock/probe", port)
	}

	storage := store.New(*dataDir)
	serviceInstance, err := service.New(storage, probe.NewHTTPProber(endpoint))
	if err != nil {
		log.Fatalf("initialize service: %v", err)
	}

	server := &http.Server{
		Handler:           httpapi.New(serviceInstance),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      45 * time.Second,
		IdleTimeout:       90 * time.Second,
		BaseContext: func(net.Listener) context.Context {
			return context.Background()
		},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown: %v", err)
		}
	}()

	log.Printf("model retirement calendar listening on %s (data=%s, probe=%s)", listener.Addr(), *dataDir, endpoint)
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
