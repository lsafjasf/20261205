package mockdata

import (
	"encoding/json"
	"net/http"
	"time"

	"costattribution/internal/domain"
)

func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/v1/calls", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, domain.EventsArchive{
			SchemaVersion: 1,
			Source:        "local-mock/calls",
			FetchedAt:     time.Now().UTC(),
			Events:        Calls(),
		})
	})
	mux.HandleFunc("/v1/tool-fees", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, domain.EventsArchive{
			SchemaVersion: 1,
			Source:        "local-mock/tool-fees",
			FetchedAt:     time.Now().UTC(),
			Events:        ToolFees(),
		})
	})
	return mux
}

func Calls() []domain.Event {
	return []domain.Event{
		call("mc-jan-001", "2026-01-05T09:15:00Z", "search", "growth", "acme", "alpha-1", 4200, 900, 1200, 0, "", "cache-assisted search"),
		call("mc-jan-002", "2026-01-06T11:40:00Z", "chat", "growth", "acme", "alpha-1", 1800, 300, 0, 0, "", "support chat"),
		call("mc-jan-003", "2026-01-08T14:05:00Z", "chat", "platform", "globex", "beta-2", 6000, 1200, 0, 0, "", "batch chat"),
		call("mc-jan-004", "2026-01-10T09:20:00Z", "search", "growth", "acme", "alpha-1", 3000, 700, 0, 0, "mc-jan-001", "retry after timeout"),
		call("mc-jan-005", "2026-01-15T16:30:00Z", "report", "platform", "initech", "beta-2", 9000, 2000, 2500, 800, "", "long report"),
		call("mc-jan-006", "2026-01-25T10:10:00Z", "chat", "support", "initech", "alpha-1", 2400, 500, 0, 0, "", "legacy manual attribution"),
		call("mc-feb-001", "2026-02-02T08:45:00Z", "search", "growth", "acme", "alpha-1", 5000, 1300, 2000, 0, "", "cache-assisted search"),
		call("mc-feb-002", "2026-02-07T12:25:00Z", "chat", "growth", "globex", "beta-2", 2500, 600, 0, 0, "", "support chat"),
		call("mc-feb-003", "2026-02-09T15:00:00Z", "report", "platform", "initech", "beta-2", 7000, 1700, 3000, 500, "", "monthly report"),
		call("mc-feb-004", "2026-02-12T09:30:00Z", "search", "growth", "acme", "alpha-1", 3600, 800, 0, 0, "mc-feb-001", "retry after rate limit"),
		call("mc-feb-005", "2026-02-24T17:10:00Z", "chat", "support", "globex", "beta-2", 1500, 250, 0, 0, "", "support chat"),
		call("mc-feb-006", "2026-02-26T10:00:00Z", "report", "platform", "initech", "gamma-3", 2000, 300, 0, 0, "", "unknown model intentionally missing price"),
	}
}

func ToolFees() []domain.Event {
	return []domain.Event{
		tool("tc-jan-001", "2026-01-05T09:16:00Z", "search", "growth", "acme", "web_search", 3),
		tool("tc-jan-002", "2026-01-15T16:31:00Z", "report", "platform", "initech", "code_exec", 2),
		tool("tc-jan-003", "2026-01-20T10:05:00Z", "chat", "support", "globex", "web_search", 1),
		tool("tc-feb-001", "2026-02-03T08:50:00Z", "search", "growth", "acme", "web_search", 2),
		tool("tc-feb-002", "2026-02-18T13:20:00Z", "report", "platform", "initech", "code_exec", 4),
		tool("tc-feb-003", "2026-02-27T11:00:00Z", "report", "platform", "initech", "browser_fetch", 2),
	}
}

func call(id, ts, feature, team, customer, model string, in, out, cacheRead, cacheWrite int64, retryOf, note string) domain.Event {
	t := mustTime(ts)
	usage := &domain.Usage{
		InputTokens:      in,
		OutputTokens:     out,
		CacheReadTokens:  cacheRead,
		CacheWriteTokens: cacheWrite,
	}
	return domain.Event{
		ID: id, Kind: domain.KindModelCall, Timestamp: t,
		Feature: feature, Team: team, Customer: customer,
		Model: model, RetryOf: retryOf, Usage: usage, Note: note,
	}
}

func tool(id, ts, feature, team, customer, name string, calls int64) domain.Event {
	t := mustTime(ts)
	count := calls
	return domain.Event{
		ID: id, Kind: domain.KindToolCall, Timestamp: t,
		Feature: feature, Team: team, Customer: customer,
		Tool: name, ToolCalls: &count, Note: "local mock tool fee sample",
	}
}

func mustTime(value string) time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return t
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(value)
}
