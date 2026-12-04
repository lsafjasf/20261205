package merge

import "paragraphmerge/internal/content"

// UnionCitations merges citation lists from both editors (and optionally the
// base paragraph), de-duplicating by content.CitationKey. Order is stable:
// base citations first, then editor A's, then editor B's, so accepting one
// editor's text never removes citations attached by the other editor.
func UnionCitations(lists ...[]content.Citation) []content.Citation {
	seen := make(map[string]struct{})
	out := make([]content.Citation, 0)
	for _, list := range lists {
		for _, citation := range list {
			key := content.CitationKey(citation)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, citation)
		}
	}
	return out
}

// citationSourceIDs collects the distinct source IDs referenced by a
// paragraph's citations.
func citationSourceIDs(citations []content.Citation) []string {
	ids := make([]string, 0, len(citations))
	for _, citation := range citations {
		if citation.SourceID != "" {
			ids = append(ids, citation.SourceID)
		}
	}
	return ids
}
