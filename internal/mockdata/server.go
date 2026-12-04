package mockdata

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"audit-export/internal/audit"
)

// NewMockServer builds the local mock HTTP server that serves the
// anomaly correlation samples and raw chain events. It uses only the
// Go standard library.
func NewMockServer() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"service": "audit-mock", "ok": true, "source": SourceTag,
			"time": time.Now().UTC().Format(time.RFC3339),
		})
	})

	mux.HandleFunc("GET /mock/anomaly-samples", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, SampleEnvelope{Source: SourceTag, Samples: AnomalySamples()})
	})

	mux.HandleFunc("GET /mock/events", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"source": SourceTag, "events": AllMockEvents()})
	})

	mux.HandleFunc("GET /mock/chains/{traceID}", func(w http.ResponseWriter, r *http.Request) {
		traceID := r.PathValue("traceID")
		events := make([]audit.Event, 0)
		for _, ev := range AllMockEvents() {
			if ev.TraceID == traceID {
				events = append(events, ev)
			}
		}
		if len(events) == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "chain not found", "trace_id": traceID})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"source": SourceTag, "trace_id": traceID, "events": events})
	})

	return logRequests(mux)
}

// RunServer starts the mock server on addr and blocks until it exits.
func RunServer(addr string) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           NewMockServer(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("audit mock server listening on http://%s", addr)
	return srv.ListenAndServe()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("mock %s %s (%s)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
