package content

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// Signature is a stable fingerprint of a paragraph covering both its text
// and its citation set. Two paragraphs with equal signatures are treated
// as unchanged relative to each other by the three-way merge.
func Signature(p Paragraph) string {
	ids := make([]string, 0, len(p.Citations))
	for _, c := range p.Citations {
		ids = append(ids, c.CitationID)
	}
	sort.Strings(ids)

	h := sha256.New()
	h.Write([]byte(p.Text))
	h.Write([]byte{0})
	h.Write([]byte(strings.Join(ids, ",")))
	return hex.EncodeToString(h.Sum(nil))
}

// CitationKey returns the identity key used when unioning citations from
// both editors. CitationID is the primary key; a citation without an ID
// falls back to its source URL.
func CitationKey(c Citation) string {
	if c.CitationID != "" {
		return "id:" + c.CitationID
	}
	return "url:" + c.URL
}
