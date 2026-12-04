// Command ebudget runs the error-budget consumption and availability
// dashboard. It uses only the Go 1.24 standard library and a local mock model;
// no external services or third-party modules are required.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"ebudget/internal/web"
)

func main() {
	logger := log.New(os.Stderr, "", log.LstdFlags)

	port := flag.String("port", envOr("PORT", "18091"), "TCP port to listen on (env PORT)")
	host := flag.String("host", "127.0.0.1", "bind host")
	overrideFile := flag.String("override-file", envOr("OVERRIDE_FILE", "override.json"),
		"JSON file for the manual override with expiry (env OVERRIDE_FILE)")
	probeInterval := flag.Duration("probe-interval", time.Second, "background recovery probe interval")
	flag.Parse()

	overridePath, err := filepath.Abs(*overrideFile)
	if err != nil {
		logger.Fatalf("resolve override path: %v", err)
	}

	addr := net.JoinHostPort(*host, *port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Fatalf("listen on %s: %v (port already in use? set -port or PORT)", addr, err)
	}

	// The pipeline calls the local mock over loopback HTTP, so derive the
	// base URL from the actual listener address.
	baseURL := fmt.Sprintf("http://%s", listener.Addr().String())
	server := web.New(web.Options{
		OverridePath:  overridePath,
		BaseURL:       baseURL,
		ProbeInterval: *probeInterval,
		Logger:        logger,
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	server.StartProbeLoop(ctx)

	httpServer := &http.Server{
		Handler:           server.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Printf("error-budget dashboard listening on http://%s", listener.Addr().String())
		logger.Printf("  错误预算消耗页: http://%s/budget", listener.Addr().String())
		logger.Printf("  可用性页:       http://%s/availability", listener.Addr().String())
		logger.Printf("  人工覆盖文件:   %s", overridePath)
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
		close(serveErr)
	}()

	select {
	case <-ctx.Done():
		logger.Printf("shutdown signal received, stopping HTTP server…")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			logger.Printf("graceful shutdown failed: %v", err)
		}
	case err := <-serveErr:
		if err != nil {
			logger.Fatalf("HTTP server error: %v", err)
		}
	}
	logger.Printf("ebudget stopped")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
