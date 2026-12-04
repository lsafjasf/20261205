// Command trajectory-scorer runs the agent-trajectory scoring service.
// Standard library only.
package main

import (
	"flag"
	"log"
	"net/http"

	"trajectory-scorer/internal/auth"
	"trajectory-scorer/internal/mock"
	"trajectory-scorer/internal/rules"
	"trajectory-scorer/internal/server"
	"trajectory-scorer/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	mockDir := flag.String("mock-dir", "mock", "directory of mock trajectory JSON files")
	rulesDir := flag.String("rules-dir", "rules", "directory of scoring rule versions")
	dataFile := flag.String("data", "data/results.json", "append-only scoring results file")
	flag.Parse()

	mocks, err := mock.Load(*mockDir)
	if err != nil {
		log.Fatalf("load mocks: %v", err)
	}
	ruleSet, err := rules.Load(*rulesDir)
	if err != nil {
		log.Fatalf("load rules: %v", err)
	}
	results, err := store.Open(*dataFile)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	authenticator := auth.New(map[string]auth.Identity{
		"token-admin":   {Name: "admin", Role: auth.RoleAdmin},
		"token-auditor": {Name: "auditor", Role: auth.RoleAuditor},
		"token-alice":   {Name: "alice", Role: auth.RoleViewer},
		"token-bob":     {Name: "bob", Role: auth.RoleViewer},
	})

	srv := server.New(mocks, ruleSet, results, authenticator)
	log.Printf("trajectory-scorer listening on %s (rules: %v, latest %s)",
		*addr, ruleSet.Versions(), ruleSet.Latest())
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}
