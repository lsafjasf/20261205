package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"attachmentlifecycle/internal/lifecycle"
	"attachmentlifecycle/internal/mocksample"
	"attachmentlifecycle/internal/store"
	"attachmentlifecycle/internal/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18054", "HTTP listen address")
	storeDir := flag.String("store", "data/store", "persistent JSON store directory")
	objectDir := flag.String("objects", "data/objects", "uploaded object directory")
	demo := flag.Bool("demo", false, "generate deterministic lifecycle artifacts and exit")
	demoOut := flag.String("demo-out", filepath.Join("artifacts", "lifecycle-demo"), "demo output directory")
	flag.Parse()

	if *demo {
		if err := runDemo(*demoOut); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := serve(*addr, *storeDir, *objectDir); err != nil {
		log.Fatal(err)
	}
}

func serve(addr, storeDir, objectDir string) error {
	svc, err := buildService(storeDir, objectDir, nil)
	if err != nil {
		return err
	}
	srv, err := web.New(svc)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("attachment lifecycle listening on http://%s", addr)
		errCh <- httpServer.ListenAndServe()
	}()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-signals:
		log.Printf("received %s, shutting down", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(ctx)
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

func buildService(storeDir, objectDir string, clock func() time.Time) (*lifecycle.Service, error) {
	return buildServiceWithIDs(storeDir, objectDir, clock, nil)
}

func buildServiceWithIDs(storeDir, objectDir string, clock func() time.Time, ids func(string, string) string) (*lifecycle.Service, error) {
	st, err := store.Open(storeDir)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}
	parser, err := mocksample.New()
	if err != nil {
		return nil, err
	}
	opts := lifecycle.Options{ObjectDir: objectDir, Now: clock, IDs: ids}
	return lifecycle.New(st, parser, opts)
}
