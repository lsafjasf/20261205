package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ai-degrade-ladder/internal/degrade"
	"ai-degrade-ladder/internal/httpapi"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	archivePath := flag.String("archive", "runtime/status-archive.json", "JSON status archive path")
	interval := flag.Duration("interval", time.Second, "mock sampling interval")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	now := time.Now()
	engine := degrade.NewEngine(degrade.DefaultPolicy(), now)
	mock := degrade.NewMock(now)
	api := httpapi.NewServer(engine, mock, *archivePath, logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := api.Tick(now); err != nil {
		logger.Error("initial archive write", "error", err)
	}

	go func() {
		ticker := time.NewTicker(*interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case tickAt := <-ticker.C:
				if err := api.Tick(tickAt); err != nil {
					logger.Error("simulation tick", "error", err)
				}
			}
		}
	}()

	server := &http.Server{
		Addr:              *addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown", "error", err)
		}
	}()

	logger.Info("AI degradation ladder listening",
		"addr", *addr,
		"archive", *archivePath,
		"interval", interval.String())
	err := server.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("serve", "error", err)
		os.Exit(1)
	}
	if err := api.WriteCurrentArchive(time.Now()); err != nil {
		logger.Error("final archive write", "error", err)
	}
}
