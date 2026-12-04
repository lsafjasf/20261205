// Package importer loads an exported bundle into a new environment.
// Message and citation IDs are remapped, and the mapping is persisted
// to a JSON file so citations can still locate their original sources.
package importer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"sessionexport/internal/export"
	"sessionexport/internal/session"
)

// CitationSourceLink records, for every imported citation, both the new
// and the original IDs of the citation and of its source message, so a
// citation always resolves back to its original source.
type CitationSourceLink struct {
	CitationID              string `json:"citation_id"`
	OriginalCitationID      string `json:"original_citation_id"`
	SourceMessageID         string `json:"source_message_id"`
	OriginalSourceMessageID string `json:"original_source_message_id"`
	SourceURI               string `json:"source_uri,omitempty"`
}

// Mapping is the import mapping document stored as a JSON file.
type Mapping struct {
	ImportedAt        time.Time            `json:"imported_at"`
	SourceFile        string               `json:"source_file"`
	SessionID         string               `json:"session_id"`
	OriginalSessionID string               `json:"original_session_id"`
	MessageIDMap      map[string]string    `json:"message_id_map"`  // original -> new
	CitationIDMap     map[string]string    `json:"citation_id_map"` // original -> new
	CitationSources   []CitationSourceLink `json:"citation_sources"`
}

// Result summarizes an import run.
type Result struct {
	Session     session.Session
	Mapping     Mapping
	SessionFile string
	MappingFile string
}

// Run imports the bundle at bundlePath into outDir, writing
// imported_session.json and import_mapping.json.
func Run(bundlePath, outDir string) (*Result, error) {
	data, err := os.ReadFile(bundlePath)
	if err != nil {
		return nil, fmt.Errorf("read bundle: %w", err)
	}
	var bundle export.Bundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, fmt.Errorf("parse bundle: %w", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}

	mapping := Mapping{
		ImportedAt:        time.Now().UTC(),
		SourceFile:        filepath.Base(bundlePath),
		SessionID:         bundle.Session.ID + "-imported",
		OriginalSessionID: bundle.Session.ID,
		MessageIDMap:      map[string]string{},
		CitationIDMap:     map[string]string{},
	}

	imported := bundle.Session
	imported.ID = mapping.SessionID
	imported.Messages = make([]session.Message, len(bundle.Session.Messages))
	for i, m := range bundle.Session.Messages {
		nm := m
		nm.ID = fmt.Sprintf("msg-imp-%04d", i+1)
		mapping.MessageIDMap[m.ID] = nm.ID
		nm.Citations = append([]session.Citation(nil), m.Citations...)
		nm.ToolCalls = append([]session.ToolCall(nil), m.ToolCalls...)
		imported.Messages[i] = nm
	}

	// Second pass: remap citation IDs and re-point SourceMessageID
	// through the message map so citations still locate their source.
	for i := range imported.Messages {
		nm := &imported.Messages[i]
		for j := range nm.Citations {
			c := &nm.Citations[j]
			origCID := c.ID
			c.ID = fmt.Sprintf("cit-imp-%04d-%02d", i+1, j+1)
			c.MessageID = nm.ID
			mapping.CitationIDMap[origCID] = c.ID

			origSrc := c.SourceMessageID
			if newSrc, ok := mapping.MessageIDMap[origSrc]; ok {
				c.SourceMessageID = newSrc
			}
			mapping.CitationSources = append(mapping.CitationSources, CitationSourceLink{
				CitationID:              c.ID,
				OriginalCitationID:      origCID,
				SourceMessageID:         c.SourceMessageID,
				OriginalSourceMessageID: origSrc,
				SourceURI:               c.SourceURI,
			})
		}
		for j := range nm.ToolCalls {
			nm.ToolCalls[j].MessageID = nm.ID
		}
	}

	res := &Result{Session: imported, Mapping: mapping}
	res.SessionFile = filepath.Join(outDir, "imported_session.json")
	res.MappingFile = filepath.Join(outDir, "import_mapping.json")
	if err := writeJSON(res.SessionFile, imported); err != nil {
		return nil, err
	}
	if err := writeJSON(res.MappingFile, mapping); err != nil {
		return nil, err
	}
	return res, nil
}

// ResolveCitation looks up which imported message a citation points to,
// using the mapping file. It proves the original source stays locatable.
func ResolveCitation(m Mapping, originalCitationID string) (CitationSourceLink, bool) {
	newID, ok := m.CitationIDMap[originalCitationID]
	if !ok {
		return CitationSourceLink{}, false
	}
	for _, link := range m.CitationSources {
		if link.CitationID == newID {
			return link, true
		}
	}
	return CitationSourceLink{}, false
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
