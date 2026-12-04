package streammd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Checkpoint persists the confirmed paragraphs and the interruption
// position of a stream so it can be resumed later.
type Checkpoint struct {
	// Offset is the number of source bytes covered by confirmed blocks.
	Offset int `json:"offset"`
	// Blocks holds the confirmed raw Markdown blocks, in order.
	Blocks []string `json:"blocks"`
	// Tail is the unconfirmed remainder kept for resumption.
	Tail string `json:"tail"`
	// Done reports whether the stream finished cleanly.
	Done bool `json:"done"`
}

// Snapshot captures the current parser state as a Checkpoint.
func (p *Parser) Snapshot(done bool) *Checkpoint {
	blocks := make([]string, len(p.confirmed))
	copy(blocks, p.confirmed)
	return &Checkpoint{
		Offset: p.Offset(),
		Blocks: blocks,
		Tail:   p.Tail(),
		Done:   done,
	}
}

// SaveCheckpoint atomically writes the checkpoint as JSON.
func SaveCheckpoint(path string, ck *Checkpoint) error {
	data, err := json.MarshalIndent(ck, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadCheckpoint reads a checkpoint file. It returns nil without an error
// when the file does not exist.
func LoadCheckpoint(path string) (*Checkpoint, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ck Checkpoint
	if err := json.Unmarshal(data, &ck); err != nil {
		return nil, fmt.Errorf("invalid checkpoint %s: %w", path, err)
	}
	return &ck, nil
}
