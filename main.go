package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sloagent/internal/app"
)

func main() {
	archivePath := flag.String("archive", "artifacts/slo_archive.json", "path to the SLO archive JSON file")
	addr := flag.String("addr", ":8080", "HTTP listen address for the protection threshold page")
	breachBucket := flag.String("breach-bucket", "code/large", "bucket that receives breach-inducing mock samples")
	healthyPerAll := flag.Int("healthy-per-bucket", 30, "healthy mock samples generated for every bucket")
	breachExtra := flag.Int("breach-extra", 8, "additional breaching mock samples for the breach bucket")
	demoOnly := flag.Bool("demo-only", false, "run the mock demo and archive results without starting HTTP")
	serveDuration := flag.Duration("serve", 0, "auto-shutdown duration (e.g. 3s); 0 keeps serving until interrupted")
	flag.Parse()

	cfg := app.RunConfig{
		ArchivePath:   *archivePath,
		BreachBucket:  *breachBucket,
		HealthyPerAll: *healthyPerAll,
		BreachExtra:   *breachExtra,
	}
	result, err := app.RunDemo(cfg)
	if err != nil {
		log.Fatalf("demo run failed: %v", err)
	}

	fmt.Printf("demo archived to %s\n", *archivePath)
	fmt.Printf("suppressed (insufficient samples): %v\n", result.SuppressedKeys)
	fmt.Printf("auto-degraded buckets: %v\n", result.DegradedKeys)
	fmt.Printf("cooldown-skipped buckets: %v\n", result.CooldownKeys)

	if *demoOnly {
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *serveDuration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *serveDuration)
		defer cancel()
	}

	fmt.Printf("protection threshold page: http://localhost%s/\n", *addr)
	if err := app.Serve(ctx, *addr, result.Collector, result.Archive); err != nil {
		log.Fatalf("http server failed: %v", err)
	}
	fmt.Printf("server stopped at %s\n", time.Now().Format(time.RFC3339))
}
