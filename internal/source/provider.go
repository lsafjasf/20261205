// Package source provides access to the source pages referenced by
// citations. Source pages are always read behind the SourceProvider
// interface instead of being embedded into drafts.
package source

import (
	"context"
	"fmt"
	"sort"
)

// Page is the source-page view returned by a provider.
type Page struct {
	SourceID  string `json:"source_id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Domain    string `json:"domain"`
	Excerpt   string `json:"excerpt"`
	Retrieved string `json:"retrieved"`
}

// Provider reads source pages through an interface so that tests and the
// local mock never touch the network.
type Provider interface {
	// GetPage loads a single source page by its source identifier.
	GetPage(ctx context.Context, sourceID string) (Page, error)
	// GetPages loads several source pages concurrently. Implementations are
	// expected to use the standard library's concurrency primitives.
	GetPages(ctx context.Context, sourceIDs []string) (map[string]Page, error)
}

// DedupIDs returns source IDs in stable order with duplicates removed.
func DedupIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// ErrNotFound is returned when a provider has no page for a source ID.
var ErrNotFound = fmt.Errorf("source page not found")
