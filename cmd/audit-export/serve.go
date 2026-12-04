package main

import (
	"flag"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"audit-export/internal/delete"
	"audit-export/internal/export"
	"audit-export/internal/httpapi"
	"audit-export/internal/mask"
	"audit-export/internal/mockdata"
	"audit-export/internal/policy"
	"audit-export/internal/store"
)

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	dataDir := fs.String("data-dir", envOr("DATA_DIR", "./audit-data"), "JSON persistence directory")
	configDir := fs.String("config-dir", "configs", "directory with masking/deletion/rbac JSON policies")
	mockURL := fs.String("mock-url", envOr("MOCK_URL", ""), "local mock HTTP base URL (default: in-process mock)")
	withMock := fs.Bool("with-mock", false, "start the local mock HTTP server alongside the API")
	mockAddr := fs.String("mock-addr", "127.0.0.1:18091", "address for the built-in mock when --with-mock")
	seed := fs.Bool("seed", true, "seed local mock events when the store is empty")
	if err := fs.Parse(args); err != nil {
		return err
	}

	maskPolicy, err := mask.LoadPolicyFile(filepath.Join(*configDir, "masking_policy.json"))
	if err != nil {
		log.Printf("warn: %v; using built-in masking policy", err)
		maskPolicy = mask.DefaultPolicy()
	}
	deletionPolicy, err := policy.LoadDeletionConfig(filepath.Join(*configDir, "deletion_policy.json"))
	if err != nil {
		log.Printf("warn: %v; using built-in deletion allowlist", err)
		deletionPolicy = policy.DefaultDeletionConfig()
	}
	rbacConfig, err := policy.LoadRBACConfig(filepath.Join(*configDir, "rbac.json"))
	if err != nil {
		log.Printf("warn: %v; using built-in RBAC roles", err)
		rbacConfig = policy.DefaultRBACConfig()
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	if *seed && len(st.List()) == 0 {
		seedEvents := mockdata.SeedEvents()
		if err := st.Seed(seedEvents); err != nil {
			return err
		}
		log.Printf("seeded %d local mock events into %s", len(seedEvents), st.EventsPath())
	}

	masker := mask.New(maskPolicy)
	ledger, err := export.OpenLedger(*dataDir)
	if err != nil {
		return err
	}
	creator := export.NewCreator(*dataDir, st, masker, ledger)
	creator.PolicyFile = filepath.Join(*configDir, "masking_policy.json")

	switch {
	case *withMock:
		go func() {
			if err := mockdata.RunServer(*mockAddr); err != nil && err != http.ErrServerClosed {
				log.Printf("mock server exited: %v", err)
			}
		}()
		creator.Provider = mockdata.NewHTTPClient("http://" + strings.TrimPrefix(*mockAddr, ":"))
		log.Printf("wired anomaly samples from local mock http://%s", *mockAddr)
	case *mockURL != "":
		creator.Provider = mockdata.NewHTTPClient(*mockURL)
		log.Printf("wired anomaly samples from mock %s", *mockURL)
	default:
		log.Printf("using in-process local mock anomaly samples")
	}

	deleter := delete.New(st, deletionPolicy)
	rbac := policy.NewRBAC(rbacConfig)
	server := httpapi.New(httpapi.Deps{
		Store:    st,
		Masker:   masker,
		Exporter: creator,
		Deleter:  deleter,
		RBAC:     rbac,
	})

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	display := *addr
	if strings.HasPrefix(display, ":") {
		display = "127.0.0.1" + display
	}
	log.Printf("audit-export service listening on http://%s", display)
	log.Printf("audit page (permissioned): http://%s/audit  (header X-Audit-Role: auditor)", display)
	log.Printf("receipt page example:     http://%s/receipts/export-v1", display)
	return httpServer.ListenAndServe()
}
