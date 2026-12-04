package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"meetingnotes/internal/domain"
)

var ErrNotFound = errors.New("meeting not found")

// Store persists meetings as JSON files under a data directory.
type Store struct {
	dataDir string
}

func New(dataDir string) *Store {
	return &Store{dataDir: dataDir}
}

func (store *Store) meetingPath(meetingID string) string {
	return filepath.Join(store.dataDir, meetingID, "meeting.json")
}

// Load reads a meeting JSON file.
func (store *Store) Load(meetingID string) (*domain.Meeting, error) {
	data, err := os.ReadFile(store.meetingPath(meetingID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, meetingID)
		}
		return nil, err
	}
	var meeting domain.Meeting
	if err := json.Unmarshal(data, &meeting); err != nil {
		return nil, err
	}
	return &meeting, nil
}

// Save writes a meeting JSON file atomically.
func (store *Store) Save(meeting *domain.Meeting) error {
	meetingDir := filepath.Join(store.dataDir, meeting.ID)
	if err := os.MkdirAll(meetingDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(meeting, "", "  ")
	if err != nil {
		return err
	}
	target := store.meetingPath(meeting.ID)
	temporary := target + ".tmp"
	if err := os.WriteFile(temporary, data, 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, target)
}

// List returns the ids of all persisted meetings.
func (store *Store) List() ([]string, error) {
	entries, err := os.ReadDir(store.dataDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := os.Stat(store.meetingPath(entry.Name())); err == nil {
			ids = append(ids, entry.Name())
		}
	}
	return ids, nil
}
