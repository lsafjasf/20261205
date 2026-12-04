package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"llmbias/internal/llmbias"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:24028", "local mock listen address")
	dataPath := flag.String("data", "data/calibration_pairs.json", "dataset used for self-preference samples")
	flag.Parse()

	ds, err := llmbias.LoadDataset(*dataPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mockjudge:", err)
		os.Exit(1)
	}
	server, err := llmbias.StartLocalMock(ds, *addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mockjudge:", err)
		os.Exit(1)
	}
	defer server.Close()
	fmt.Fprintf(os.Stdout, "local mock listening on %s\n", server.BaseURL)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
}
