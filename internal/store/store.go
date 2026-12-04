// Package store persists forecasts and human locks in separate JSON files so
// that manual capacity locks can never be overwritten by ordinary forecasts.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"capacityplanner/internal/domain"
)

var ErrNotFound = errors.New("store: file not found")

const (
	ForecastFile = "forecasts.json"
	LockFile     = "locks.json"
)

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return err
	}
	return json.Unmarshal(data, value)
}

// SaveForecast writes the forecast document independently of any locks.
func SaveForecast(dir string, doc domain.ForecastDocument) error {
	return writeJSON(filepath.Join(dir, ForecastFile), doc)
}

// LoadForecast reads the last persisted forecast.
func LoadForecast(dir string) (domain.ForecastDocument, error) {
	var doc domain.ForecastDocument
	err := readJSON(filepath.Join(dir, ForecastFile), &doc)
	return doc, err
}

// SaveLocks replaces the lock file. Locks are maintained manually and never
// touched by SaveForecast.
func SaveLocks(dir string, locks []domain.LockedCapacity) error {
	return writeJSON(filepath.Join(dir, LockFile), locks)
}

// LoadLocks returns the stored locks, or an empty slice when none exist.
func LoadLocks(dir string) ([]domain.LockedCapacity, error) {
	var locks []domain.LockedCapacity
	err := readJSON(filepath.Join(dir, LockFile), &locks)
	if errors.Is(err, ErrNotFound) {
		return []domain.LockedCapacity{}, nil
	}
	return locks, err
}

// Snapshot copies the current forecast/lock files plus an extra document into
// a timestamped subdirectory.
func Snapshot(dir string, at string, extraName string, extra any) (string, error) {
	snapDir := filepath.Join(dir, "snapshots", at)
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		return "", err
	}
	for _, name := range []string{ForecastFile, LockFile} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", err
		}
		if err := os.WriteFile(filepath.Join(snapDir, name), data, 0o644); err != nil {
			return "", err
		}
	}
	if extra != nil {
		if err := writeJSON(filepath.Join(snapDir, extraName), extra); err != nil {
			return "", err
		}
	}
	return snapDir, nil
}
