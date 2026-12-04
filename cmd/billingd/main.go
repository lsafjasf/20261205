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

	"toolbilling/internal/billing"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	statePath := flag.String("state", "data/billing_state.json", "JSON state file")
	mockURL := flag.String("mock-url", "", "optional local mock HTTP base URL; embedded mock is used when empty")
	flag.Parse()

	store, err := billing.OpenStore(*statePath, billing.DefaultPriceRules())
	if err != nil {
		log.Fatalf("open state: %v", err)
	}
	registry, err := billing.NewMockRegistry(billing.DefaultMockTools())
	if err != nil {
		log.Fatalf("create mock registry: %v", err)
	}
	var mockClient billing.MockClient = registry
	if *mockURL != "" {
		mockClient = &billing.HTTPMockClient{BaseURL: *mockURL}
	}
	service := billing.NewService(store, mockClient)
	api := billing.NewAPI(service, registry)

	server := &http.Server{
		Addr:              *addr,
		Handler:           requestLogger(api),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		log.Printf("billing service listening on %s (state=%s)", *addr, *statePath)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	<-signals
	log.Printf("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.RequestURI(), time.Since(start).Round(time.Millisecond))
	})
}
