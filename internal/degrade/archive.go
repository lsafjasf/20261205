package degrade

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type ArchiveCurrent struct {
	Level           Level     `json:"level"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Trigger         string    `json:"trigger"`
	UserImpact      string    `json:"userImpact"`
	Since           time.Time `json:"since"`
	DurationSeconds int64     `json:"durationSeconds"`
	ReleasePct      int       `json:"releasePct"`
}

type ArchiveRecovery struct {
	Active     bool  `json:"active"`
	NextLevel  Level `json:"nextLevel"`
	ReleasePct int   `json:"releasePct"`
	Reverse    bool  `json:"reverseOrder"`
}

// ArchiveRecord is the durable projection required by the operations runbook.
type ArchiveRecord struct {
	SchemaVersion  int             `json:"schemaVersion"`
	UpdatedAt      time.Time       `json:"updatedAt"`
	Service        string          `json:"service"`
	Current        ArchiveCurrent  `json:"current"`
	TargetLevel    Level           `json:"targetLevel"`
	HealthScore    float64         `json:"healthScore"`
	Recovery       ArchiveRecovery `json:"recovery"`
	ActiveTasks    int             `json:"activeTasks"`
	Tasks          []Task          `json:"tasks"`
	LastTransition *Transition     `json:"lastTransition,omitempty"`
	History        []Transition    `json:"history"`
}

func BuildArchive(snap Snapshot) ArchiveRecord {
	activeTasks := 0
	for _, task := range snap.Tasks {
		if task.Status == "running" {
			activeTasks++
		}
	}
	var last *Transition
	if len(snap.History) > 0 {
		copyOfLast := snap.History[0]
		last = &copyOfLast
	}
	return ArchiveRecord{
		SchemaVersion: 1,
		UpdatedAt:     snap.GeneratedAt,
		Service:       "ai-service-degradation-ladder",
		Current: ArchiveCurrent{
			Level:           snap.Level,
			Code:            snap.Stage.Code,
			Name:            snap.Stage.Name,
			Trigger:         snap.Stage.Trigger,
			UserImpact:      snap.Stage.UserImpact,
			Since:           snap.Since,
			DurationSeconds: snap.DurationSeconds,
			ReleasePct:      snap.ReleasePct,
		},
		TargetLevel: snap.TargetLevel,
		HealthScore: snap.HealthScore,
		Recovery: ArchiveRecovery{
			Active:     snap.Recovery.Active,
			NextLevel:  snap.Recovery.NextLevel,
			ReleasePct: snap.Recovery.ReleasePct,
			Reverse:    snap.Recovery.ReverseOrder,
		},
		ActiveTasks:    activeTasks,
		Tasks:          snap.Tasks,
		LastTransition: last,
		History:        snap.History,
	}
}

// WriteArchive writes the current level and user impact atomically. Readers
// therefore never observe a half-written JSON document.
func WriteArchive(path string, snap Snapshot) error {
	if path == "" {
		return fmt.Errorf("archive path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create archive directory: %w", err)
	}
	data, err := json.MarshalIndent(BuildArchive(snap), "", "  ")
	if err != nil {
		return fmt.Errorf("marshal archive: %w", err)
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(filepath.Dir(path), ".status-archive-*.tmp")
	if err != nil {
		return fmt.Errorf("create archive temp file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write archive temp file: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close archive temp file: %w", err)
	}
	if err := os.Chmod(tempName, 0o644); err != nil {
		return fmt.Errorf("chmod archive temp file: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("replace archive: %w", err)
	}
	return nil
}
