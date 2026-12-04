package mocksample

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed samples.json
var sampleFiles embed.FS

// Sample is one local parse fixture.
type Sample struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Pages       int    `json:"pages"`
	Error       string `json:"error"`
}

// Result is the parser's deterministic output.
type Result struct {
	Pages int
}

// Parser matches uploaded filenames against the bundled local fixtures.
type Parser struct {
	Samples []Sample
}

// New loads the embedded fixture file. It never performs I/O outside the
// compiled binary and never calls a network parser.
func New() (*Parser, error) {
	raw, err := sampleFiles.ReadFile("samples.json")
	if err != nil {
		return nil, fmt.Errorf("read local parse samples: %w", err)
	}
	var doc struct {
		Samples []Sample `json:"samples"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decode local parse samples: %w", err)
	}
	return &Parser{Samples: doc.Samples}, nil
}

// Parse returns a fixture result or a fixture failure. Unknown files parse
// deterministically as one page.
func (p *Parser) Parse(filename, contentType string) (Result, error) {
	for _, sample := range p.Samples {
		if !matches(sample, filename, contentType) {
			continue
		}
		if sample.Error != "" {
			return Result{}, fmt.Errorf("%s", sample.Error)
		}
		return Result{Pages: sample.Pages}, nil
	}
	return Result{Pages: 1}, nil
}

func matches(sample Sample, filename, contentType string) bool {
	if sample.Filename == "" {
		return false
	}
	if strings.EqualFold(sample.Filename, filename) {
		return true
	}
	// Accept common upload prefixes while keeping the fixture local and
	// deterministic.
	if strings.HasSuffix(strings.ToLower(filename), "/"+strings.ToLower(sample.Filename)) {
		return true
	}
	if sample.ContentType != "" && contentType != "" &&
		strings.EqualFold(sample.ContentType, contentType) &&
		strings.HasSuffix(strings.ToLower(filename), "."+extension(sample.Filename)) {
		return true
	}
	return false
}

func extension(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return strings.ToLower(name[i+1:])
	}
	return ""
}
