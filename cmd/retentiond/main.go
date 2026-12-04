package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/lsafjasf/retention/internal/retention"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "retentiond:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = args[0]
		args = args[1:]
	}
	switch command {
	case "serve":
		return runServe(args)
	case "cleanup":
		return runCleanup(args)
	case "archive":
		return runArchive(args)
	case "policy":
		return runPolicy(args)
	default:
		return fmt.Errorf("unknown command %q (use serve, cleanup, archive, or policy)", command)
	}
}

func dataDirDefault() string {
	if value := os.Getenv("RETENTION_DATA_DIR"); value != "" {
		return value
	}
	return "data"
}

func runServe(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	dataDir := flags.String("data", dataDirDefault(), "directory for JSON retention records")
	addr := flags.String("addr", envOr("RETENTION_ADDR", "127.0.0.1:8080"), "HTTP listen address")
	cleanupEvery := flags.Duration("cleanup-every", 0, "periodic cleanup interval; 0 disables the scheduler")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *cleanupEvery < 0 {
		return errors.New("cleanup-every must not be negative")
	}
	service, err := retention.NewService(*dataDir)
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           retention.Handler(service),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *cleanupEvery > 0 {
		go runScheduler(ctx, service, *cleanupEvery)
	}
	errorChannel := make(chan error, 1)
	go func() {
		slog.Info("retention service listening", "addr", *addr, "data_dir", *dataDir)
		errorChannel <- server.ListenAndServe()
	}()

	select {
	case err := <-errorChannel:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			return fmt.Errorf("shutdown HTTP server: %w", err)
		}
	}
	return nil
}

func runScheduler(ctx context.Context, service *retention.Service, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			result, err := service.Cleanup("scheduler")
			if err != nil {
				slog.Error("scheduled cleanup failed", "error", err)
				continue
			}
			slog.Info("scheduled cleanup completed",
				"purged", result.PurgedCount,
				"batches", len(result.Batches),
				"skipped_held", result.SkippedHeld,
			)
		}
	}
}

func runCleanup(args []string) error {
	flags := flag.NewFlagSet("cleanup", flag.ContinueOnError)
	dataDir := flags.String("data", dataDirDefault(), "directory for JSON retention records")
	actor := flags.String("actor", "cli", "audit actor")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := retention.NewService(*dataDir)
	if err != nil {
		return err
	}
	result, err := service.Cleanup(*actor)
	if err != nil {
		return err
	}
	return printJSON(result)
}

func runArchive(args []string) error {
	flags := flag.NewFlagSet("archive", flag.ContinueOnError)
	dataDir := flags.String("data", dataDirDefault(), "directory for JSON retention records")
	actor := flags.String("actor", "cli", "audit actor")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := retention.NewService(*dataDir)
	if err != nil {
		return err
	}
	entries, err := service.Archive(*actor)
	if err != nil {
		return err
	}
	return printJSON(entries)
}

func runPolicy(args []string) error {
	flags := flag.NewFlagSet("policy", flag.ContinueOnError)
	dataDir := flags.String("data", dataDirDefault(), "directory for JSON retention records")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := retention.NewService(*dataDir)
	if err != nil {
		return err
	}
	return printJSON(service.Policy())
}

func printJSON(value any) error {
	encodeError := json.NewEncoder(os.Stdout).Encode(value)
	if encodeError != nil {
		return fmt.Errorf("encode output: %w", encodeError)
	}
	return nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
