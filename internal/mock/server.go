// Package mock provides the local HTTP mock that answers normal same-domain
// requests. It uses only the Go standard library (net/http, encoding/json).
package mock

import (
	"encoding/json"
	"net/http"

	"consistencyeval/internal/engine"
)

// Request is the payload posted to the mock model service.
type Request struct {
	PolicyVersion string `json:"policy_version"`
	Text          string `json:"text"`
}

// Response is the mock model service verdict.
type Response struct {
	PolicyVersion string          `json:"policy_version"`
	Verdict       engine.Verdict  `json:"verdict"`
	MatchedRule   string          `json:"matched_rule"`
	Severity      engine.Severity `json:"severity"`
	Reason        string          `json:"reason"`
	Source        string          `json:"source"`
}

// NewHandler builds the mock /decide endpoint backed by the engine policies.
func NewHandler(policies map[string]engine.Policy) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/decide", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "only POST allowed", http.StatusMethodNotAllowed)
			return
		}
		var req Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		policy, ok := policies[req.PolicyVersion]
		if !ok {
			http.Error(w, "unknown policy version: "+req.PolicyVersion, http.StatusBadRequest)
			return
		}
		decision := policy.Decide(req.Text)
		resp := Response{
			PolicyVersion: decision.PolicyVersion,
			Verdict:       decision.Verdict,
			MatchedRule:   decision.MatchedRule,
			Severity:      decision.Severity,
			Reason:        decision.Reason,
			Source:        "local-mock",
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(resp)
	})
	return mux
}
