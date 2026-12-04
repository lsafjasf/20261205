package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// FileStore persists original upload bytes. Failed and corrupted files
// are deliberately retained so users can inspect or retry them.
type FileStore struct {
	root *os.Root
	path string
}

// NewFileStore opens (or creates) the on-disk storage directory.
func NewFileStore(base string) (*FileStore, error) {
	dir := filepath.Join(base, "files")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("创建文件存储目录: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("打开受限根目录: %w", err)
	}
	return &FileStore{root: root, path: dir}, nil
}

// Close releases the restricted directory handle.
func (s *FileStore) Close() error { return s.root.Close() }

// NewID generates an opaque attachment identifier.
func NewID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("att-%d", os.Getpid())
	}
	return hex.EncodeToString(buf)
}

// Save streams one file into the store under kind/id, returning the
// store-relative path. Reads are bounded by maxBytes.
func (s *FileStore) Save(id string, kind string, r io.Reader, maxBytes int64) (string, int64, error) {
	relDir := filepath.Join(kind)
	absDir := filepath.Join(s.path, relDir)
	if err := os.MkdirAll(absDir, 0o750); err != nil {
		return "", 0, fmt.Errorf("创建分类目录: %w", err)
	}
	relPath := filepath.Join(relDir, id)

	file, err := s.root.Create(relPath)
	if err != nil {
		return "", 0, fmt.Errorf("创建目标文件: %w", err)
	}
	limited := io.LimitReader(r, maxBytes+1)
	size, err := io.Copy(file, limited)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = s.root.Remove(relPath)
		return "", 0, err
	}
	if size > maxBytes {
		_ = s.root.Remove(relPath)
		return "", size, ErrTooLarge
	}
	return filepath.ToSlash(relPath), size, nil
}

// Open returns a reader for a stored file. The file is kept even when
// scanning or parsing fails.
func (s *FileStore) Open(relPath string) (*os.File, error) {
	return s.root.Open(safeRel(relPath))
}

// ReadAll loads a stored file, e.g. for a retry.
func (s *FileStore) ReadAll(relPath string) ([]byte, error) {
	file, err := s.Open(relPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

// Remove deletes one retained file, used by explicit delete requests.
func (s *FileStore) Remove(relPath string) error {
	return s.root.Remove(safeRel(relPath))
}

// Path returns the absolute base path for diagnostics.
func (s *FileStore) Path() string { return s.path }

// ErrTooLarge signals that a streamed file exceeded its size budget.
var ErrTooLarge = errors.New("文件超过大小上限")

func safeRel(relPath string) string {
	clean := filepath.Clean(relPath)
	return strings.TrimPrefix(clean, "/")
}
