package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"usageexport/internal/usage"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "JSON data directory")
	tenantID := flag.String("tenant", envOr("USAGE_TENANT_ID", "tenant_alpha"), "current customer tenant")
	flag.Parse()

	store, err := usage.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("load usage data: %v", err)
	}
	if err := bootstrapExport(store, *tenantID); err != nil {
		log.Fatalf("bootstrap export: %v", err)
	}
	webRoot, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatalf("load web assets: %v", err)
	}
	server := usage.NewServer(store, *tenantID, webRoot)

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	log.Printf("customer usage export listening on %s for tenant %s", *addr, *tenantID)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}

func bootstrapExport(store *usage.Store, tenantID string) error {
	snapshot := store.Snapshot(tenantID)
	if len(snapshot.Exports) > 0 {
		return nil
	}
	at := time.Now().UTC()
	period, err := usage.DefaultPeriod(snapshot, at)
	if err != nil {
		return err
	}
	record, err := store.CreateExport(usage.ExportRequest{
		TenantID: tenantID,
		Period:   period,
		Filters:  usage.Filters{Function: "all", Model: "all"},
		Kind:     usage.KindStandard,
	})
	if err != nil {
		return err
	}
	log.Printf("created initial export %s for %s", record.ID, tenantID)
	return nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
