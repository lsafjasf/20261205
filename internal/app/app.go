// Package app wires the engine, local mock parser and JSON archives.
package app

import (
	"time"

	"multimodalchat/internal/archive"
	"multimodalchat/internal/attachment"
	"multimodalchat/internal/engine"
	"multimodalchat/internal/stream"
)

// Bundle groups the constructed components for reuse by demo and server.
type Bundle struct {
	Engine *engine.Engine
	Parser *attachment.MockParser
	Stream *stream.Stream
}

// Build opens both JSON archives and assembles the engine.
func Build(dataDir string, parseDelay time.Duration) (*Bundle, error) {
	failures, err := archive.Open[engine.FailedRecord](dataDir, "failed_attachments.json")
	if err != nil {
		return nil, err
	}
	dedupLog, err := archive.Open[attachment.DedupRecord](dataDir, "attachment_dedup.json")
	if err != nil {
		return nil, err
	}

	s := stream.New()
	parser := attachment.NewMockParser(parseDelay)
	eng := engine.New(s, parser, attachment.NewDedupTable(), failures, dedupLog)
	return &Bundle{Engine: eng, Parser: parser, Stream: s}, nil
}
