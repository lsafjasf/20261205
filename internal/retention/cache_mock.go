package retention

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// cacheEntry is deliberately metadata-only. The local JSON mock represents a
// downstream cache that must never keep serving purged content.
type cacheEntry struct {
	RecordID  string    `json:"record_id"`
	Kind      Kind      `json:"kind"`
	SubjectID string    `json:"subject_id,omitempty"`
	CachedAt  time.Time `json:"cached_at"`
}

type cacheFile struct {
	SchemaVersion int                   `json:"schema_version"`
	Entries       map[string]cacheEntry `json:"entries"`
}

type cacheMock struct {
	path string
	mu   sync.Mutex
	now  func() time.Time
}

func newCacheMock(path string, now func() time.Time) *cacheMock {
	return &cacheMock{path: path, now: now}
}

func (c *cacheMock) read() (cacheFile, error) {
	payload := cacheFile{
		SchemaVersion: schemaVersion,
		Entries:       map[string]cacheEntry{},
	}
	found, err := readJSONFile(c.path, &payload)
	if err != nil {
		return cacheFile{}, fmt.Errorf("read local cache mock: %w", err)
	}
	if !found {
		return payload, nil
	}
	if payload.SchemaVersion != schemaVersion {
		return cacheFile{}, fmt.Errorf("unsupported cache schema version %d", payload.SchemaVersion)
	}
	if payload.Entries == nil {
		payload.Entries = map[string]cacheEntry{}
	}
	return payload, nil
}

func (c *cacheMock) seed(record Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	payload, err := c.read()
	if err != nil {
		return err
	}
	payload.Entries[record.ID] = cacheEntry{
		RecordID:  record.ID,
		Kind:      record.Kind,
		SubjectID: record.SubjectID,
		CachedAt:  c.now(),
	}
	return writeJSONAtomic(c.path, payload)
}

// invalidateAndVerify deletes the record keys, writes the local mock, and then
// rereads the file. Cleanup only reports cache success after that reread.
func (c *cacheMock) invalidateAndVerify(recordIDs []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	payload, err := c.read()
	if err != nil {
		return err
	}
	for _, recordID := range recordIDs {
		delete(payload.Entries, recordID)
	}
	if err := writeJSONAtomic(c.path, payload); err != nil {
		return fmt.Errorf("write local cache mock: %w", err)
	}
	verification, err := c.read()
	if err != nil {
		return fmt.Errorf("verify local cache mock: %w", err)
	}
	for _, recordID := range recordIDs {
		if _, exists := verification.Entries[recordID]; exists {
			return fmt.Errorf("cache entry %q remains after invalidation", recordID)
		}
	}
	return nil
}

func (c *cacheMock) entries() (map[string]cacheEntry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	payload, err := c.read()
	if err != nil {
		return nil, err
	}
	return payload.Entries, nil
}

func ensureCacheFile(path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return writeJSONAtomic(path, cacheFile{
			SchemaVersion: schemaVersion,
			Entries:       map[string]cacheEntry{},
		})
	} else if err != nil {
		return err
	}
	return nil
}
