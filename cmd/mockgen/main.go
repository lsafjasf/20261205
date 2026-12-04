// Command mockgen runs the local mock generator service that supplies
// regenerated sentences. It deliberately stays a separate loopback HTTP
// service so regeneration is "obtained from a local mock" rather than inlined.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"

	"github.com/lsafjasf/20261205/internal/service"
	"github.com/lsafjasf/20261205/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8091", "listen address for the local mock generator")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "mock-generator"})
	})
	mux.HandleFunc("/regenerate", handleRegenerate)

	log.Printf("local mock generator listening on http://%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}

func handleRegenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req service.RegenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	result := service.RegenResult{
		Text: regenerateText(req.Text, len(req.EvidenceHints)),
	}
	for _, hint := range req.EvidenceHints {
		result.Citations = append(result.Citations, store.Citation{
			ID:         hint.CitationID,
			EvidenceID: "", // service re-pins by locator to the newest version
			Stale:      false,
		})
		result.Evidence = append(result.Evidence, store.Evidence{
			SourceID:      hint.SourceID,
			SourceVersion: hint.SourceVersion,
			Locator:       hint.Locator,
			Quote:         hint.Quote,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

// regenerateText is the mock's deterministic "generation" behaviour.
func regenerateText(original string, citationCount int) string {
	text := "[regenerated against current sources] " + original
	if citationCount == 0 {
		return text
	}
	return text
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
