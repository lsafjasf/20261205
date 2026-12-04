package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"creditledger/internal/ledger"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data-dir", "data/ledger", "Directory for JSON settlement files and audit log")
	defaultPrincipal := flag.String("principal", "finance-admin", "Default principal when no credentials are supplied")
	sweepInterval := flag.Duration("sweep-interval", time.Second, "Timeout reservation sweep interval")
	flag.Parse()

	if err := run(*addr, *dataDir, *defaultPrincipal, *sweepInterval); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func run(addr, dataDir, defaultPrincipal string, sweepInterval time.Duration) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	auditLog, err := ledger.NewAuditLog(filepath.Join(dataDir, "audit.jsonl"))
	if err != nil {
		return err
	}
	store, err := ledger.New(ledger.WithAuditLog(auditLog))
	if err != nil {
		_ = auditLog.Close()
		return err
	}
	defer func() { _ = store.Close() }()

	store.EnsureAccount("acct-demo", 1_000_000, ledger.CurrencyCNY)
	store.EnsureAccount("acct-concurrency-demo", 10_000, ledger.CurrencyCNY)
	store.EnsureAccount(ledger.MockLateBillAccountID, 1_000_000, ledger.CurrencyCNY)

	delivery, err := ledger.NewDeliveryRouter(dataDir)
	if err != nil {
		return err
	}
	registry := ledger.NewDefaultPrincipalRegistry()
	server := ledger.NewServer(
		store,
		delivery,
		ledger.WithPrincipalRegistry(registry),
		ledger.WithDefaultPrincipal(defaultPrincipal),
	)

	go store.RunTimeoutSweeper(ctx, sweepInterval)

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("credit ledger API: http://%s/api/v1/occupancy", addr)
		log.Printf("occupancy page:   http://%s/occupancy", addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	select {
	case err := <-serverErrors:
		return err
	case <-ctx.Done():
		log.Printf("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	}
}
