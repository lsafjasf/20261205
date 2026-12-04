package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"content.safety/simulator/internal/httpapi"
	"content.safety/simulator/internal/mock"
	"content.safety/simulator/internal/policy"
	"content.safety/simulator/internal/samples"
	"content.safety/simulator/internal/simulator"
	"content.safety/simulator/internal/snapshot"
)

func main() {
	addr := envOr("ADDR", ":8080")
	snapshotDir := envOr("SNAPSHOT_DIR", "data/snapshots")

	store, err := snapshot.NewStore(snapshotDir)
	if err != nil {
		log.Fatal(err)
	}
	service, err := simulator.NewService(
		samples.Fixed,
		mock.NewClassifier(),
		policy.Old,
		policy.New,
		store,
	)
	if err != nil {
		log.Fatal(err)
	}
	server := httpapi.NewServer(service, samples.Fixed, policy.Old, policy.New, httpapi.Assets())

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	shutdownContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-shutdownContext.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("content safety simulator listening on http://%s (snapshots: %s)", displayAddress(addr), store.Dir())
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func displayAddress(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" {
		host = "localhost"
	}
	return net.JoinHostPort(host, port)
}
