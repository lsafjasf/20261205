// Package archive persists failed-attachment and dedup records to local JSON
// files. Records are append-only; each write is atomic so partial files can
// never be observed even with concurrent writers.
package archive

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// JSONFile is a mutex-guarded append-only JSON array on disk.
type JSONFile[T any] struct {
	mu   sync.Mutex
	path string
}

// Open creates the archive directory and file when needed.
func Open[T any](dir, name string) (*JSONFile[T], error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f := &JSONFile[T]{path: filepath.Join(dir, name)}
	if _, err := os.Stat(f.path); os.IsNotExist(err) {
		if err := os.WriteFile(f.path, []byte("[]\n"), 0o644); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// Path exposes the on-disk location for reporting.
func (f *JSONFile[T]) Path() string { return f.path }

// Append reads the current array, adds the record and atomically replaces
// the file via rename. The lock makes concurrent appends safe.
func (f *JSONFile[T]) Append(record T) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	records := make([]T, 0)
	if raw, err := os.ReadFile(f.path); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &records); err != nil {
			return err
		}
	}
	records = append(records, record)

	encoded, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')

	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, encoded, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f.path)
}

// Load returns every record currently stored.
func (f *JSONFile[T]) Load() ([]T, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, err := os.ReadFile(f.path)
	if err != nil {
		return nil, err
	}
	records := make([]T, 0)
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, err
	}
	return records, nil
}
