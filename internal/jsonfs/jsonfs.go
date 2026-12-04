package jsonfs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Store keeps every JSON file inside one directory opened with the
// Go 1.24 os.Root API, so a file name can never escape the data dir.
type Store struct {
	root *os.Root
	dir  string
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("jsonfs: create data directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("jsonfs: open data directory %q: %w", dir, err)
	}
	return &Store{root: root, dir: dir}, nil
}

func (s *Store) Close() error {
	return s.root.Close()
}

// load decodes name into v. A missing file is not an error: v stays at
// its zero value so a fresh install starts with no grants or tutorial
// progress.
func (s *Store) Load(name string, v any) error {
	file, err := s.root.Open(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("jsonfs: read %s: %w", name, err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return fmt.Errorf("jsonfs: read %s: %w", name, err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("jsonfs: parse %s: %w", name, err)
	}
	return nil
}

// writeAtomically writes to a temp file then renames it inside the
// os.Root, so readers never observe a partially written JSON document.
func (s *Store) WriteAtomically(name string, v any) error {
	if err := validateLeafName(name); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("jsonfs: encode %s: %w", name, err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(s.dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("jsonfs: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("jsonfs: write temp file: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("jsonfs: chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("jsonfs: close temp file: %w", err)
	}

	leafName := filepath.Base(tmpName)
	if err := validateLeafName(leafName); err != nil {
		return fmt.Errorf("jsonfs: temp file escaped data directory: %w", err)
	}

	// os.Root.Rename only landed in Go 1.25. The temp file was created
	// inside the same confined directory, so a same-directory os.Rename
	// is atomic on POSIX and cannot land outside the data dir.
	destination := filepath.Join(s.dir, name)
	if err := os.Rename(tmpName, destination); err != nil {
		return fmt.Errorf("jsonfs: replace %s: %w", name, err)
	}
	return nil
}

func validateLeafName(name string) error {
	if name == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("jsonfs: invalid storage file name %q", name)
	}
	return nil
}
