package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"costattribution/internal/api"
	"costattribution/internal/domain"
	"costattribution/internal/ingest"
	"costattribution/internal/mockdata"
	"costattribution/internal/period"
	"costattribution/internal/recompute"
	"costattribution/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = runServe(os.Args[2:])
	case "demo":
		err = runDemo(os.Args[2:])
	case "ingest":
		err = runIngest(os.Args[2:])
	case "report":
		err = runReport(os.Args[2:])
	case "validate":
		err = runValidate(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
}

func usage() {
	fmt.Println(`model cost attribution

usage:
  attribution demo    [-data ./data] [-addr 127.0.0.1:8080]
  attribution serve   [-data ./data] [-addr 127.0.0.1:8080] [-state ./data/state.json]
  attribution ingest  [-data ./data] [-mock http://127.0.0.1:8091]
  attribution report  [-data ./data] [-from 2026-01] [-to 2026-02] [-as-of 2026-03-01]
  attribution validate [-data ./data]

The demo command starts a local mock on an ephemeral port, ingests call and
tool-fee samples over HTTP, then serves the analysis page.`)
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dataDir := fs.String("data", "./data", "archive directory")
	addr := fs.String("addr", "127.0.0.1:8080", "listen address")
	statePath := fs.String("state", "", "recompute state path (defaults under data dir)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return serve(*dataDir, *addr, *statePath, false)
}

func runDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	dataDir := fs.String("data", "./data", "archive directory")
	addr := fs.String("addr", "127.0.0.1:8080", "analysis listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	mockURL := "http://" + listener.Addr().String()
	go func() {
		_ = http.Serve(listener, mockdata.Handler())
	}()
	defer listener.Close()
	archive, err := ingest.FromMock(context.Background(), mockURL)
	if err != nil {
		return err
	}
	var existing domain.EventsArchive
	eventsPath := filepath.Join(*dataDir, store.EventsFile)
	if raw, readErr := os.ReadFile(eventsPath); readErr == nil {
		_ = json.Unmarshal(raw, &existing)
	}
	merged := ingest.Merge(existing, archive)
	st := store.New(*dataDir)
	if err := st.SaveEvents(merged); err != nil {
		return err
	}
	log.Printf("ingested %d call/tool-fee samples from local mock %s", len(merged.Events), mockURL)
	return serve(*dataDir, *addr, "", false)
}

func runIngest(args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	dataDir := fs.String("data", "./data", "archive directory")
	mockURL := fs.String("mock", "http://127.0.0.1:8091", "local mock base URL")
	if err := fs.Parse(args); err != nil {
		return err
	}
	archive, err := ingest.FromMock(context.Background(), *mockURL)
	if err != nil {
		return err
	}
	var existing domain.EventsArchive
	eventsPath := filepath.Join(*dataDir, store.EventsFile)
	if raw, readErr := os.ReadFile(eventsPath); readErr == nil {
		_ = json.Unmarshal(raw, &existing)
	}
	merged := ingest.Merge(existing, archive)
	if err := store.New(*dataDir).SaveEvents(merged); err != nil {
		return err
	}
	fmt.Printf("events: %d\nsource: %s\n", len(merged.Events), merged.Source)
	return nil
}

func runReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	dataDir := fs.String("data", "./data", "archive directory")
	from := fs.String("from", "", "first period YYYY-MM")
	to := fs.String("to", "", "last period YYYY-MM")
	asOf := fs.String("as-of", "", "report cutoff RFC3339 or YYYY-MM-DD")
	statePath := fs.String("state", "", "recompute state path")
	noPersist := fs.Bool("no-persist", false, "do not write recompute state")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st := store.New(*dataDir)
	data, inputs, err := st.Inputs(time.Now().UTC())
	if err != nil {
		return err
	}
	fromKey, toKey, err := resolveRange(*from, *to, &data.Events)
	if err != nil {
		return err
	}
	cutoff, err := resolveAsOf(*asOf, &data.Events)
	if err != nil {
		return err
	}
	inputs.AsOf = cutoff
	path := *statePath
	if path == "" && !*noPersist {
		path = st.StatePath()
	}
	runner, err := recompute.NewRunner(path)
	if err != nil {
		return err
	}
	runner.DisablePersist = *noPersist
	analysis, err := runner.Analyze(inputs, fromKey, toKey)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(analysis)
}

func runValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	dataDir := fs.String("data", "./data", "archive directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st := store.New(*dataDir)
	data, err := st.Load()
	if err != nil {
		return err
	}
	names, err := st.ArchiveIndex()
	if err != nil {
		return err
	}
	out := map[string]any{
		"archives":       names,
		"events":         len(data.Events.Events),
		"price_versions": len(data.Prices.Versions),
		"budgets":        len(data.Budgets.Budgets),
		"rules":          len(data.Rules.Rules),
		"adjustments":    len(data.Adjustments.Adjustments),
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func serve(dataDir, addr, statePath string, noPersist bool) error {
	if statePath == "" {
		statePath = store.New(dataDir).StatePath()
	}
	runner, err := recompute.NewRunner(statePath)
	if err != nil {
		return err
	}
	runner.DisablePersist = noPersist
	server := &api.Server{Store: store.New(dataDir), Runner: runner}
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("analysis page: http://%s/", addr)
	log.Printf("local mock:    http://%s/mock/v1/calls", addr)
	return httpServer.ListenAndServe()
}

func resolveRange(from, to string, archive *domain.EventsArchive) (string, string, error) {
	if len(archive.Events) == 0 {
		return "", "", fmt.Errorf("no events in archive")
	}
	minT, maxT := archive.Events[0].Timestamp, archive.Events[0].Timestamp
	for _, event := range archive.Events {
		if event.Timestamp.Before(minT) {
			minT = event.Timestamp
		}
		if event.Timestamp.After(maxT) {
			maxT = event.Timestamp
		}
	}
	if from == "" {
		from = period.Of(minT).Key
	}
	if to == "" {
		to = period.Of(maxT).Key
	}
	if _, err := period.Parse(from); err != nil {
		return "", "", err
	}
	if _, err := period.Parse(to); err != nil {
		return "", "", err
	}
	return from, to, nil
}

func resolveAsOf(value string, archive *domain.EventsArchive) (time.Time, error) {
	if value == "" {
		if len(archive.Events) == 0 {
			return time.Time{}, fmt.Errorf("no events in archive")
		}
		latest := archive.Events[0].Timestamp
		for _, event := range archive.Events {
			if event.Timestamp.After(latest) {
				latest = event.Timestamp
			}
		}
		return period.Of(latest).To, nil
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", value); err == nil {
		return t.Add(24 * time.Hour).UTC(), nil
	}
	return time.Time{}, fmt.Errorf("as-of must be RFC3339 or YYYY-MM-DD")
}
