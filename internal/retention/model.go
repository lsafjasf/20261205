package retention

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

type RecordStatus string

const (
	RecordActive RecordStatus = "active"
	RecordPurged RecordStatus = "purged"
)

// Record is one retained AI data object. Purged records remain as tombstones
// so the archive and audit trail can prove that the content was removed.
type Record struct {
	ID              string            `json:"id"`
	Kind            Kind              `json:"kind"`
	SubjectID       string            `json:"subject_id,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
	ExpiresAt       time.Time         `json:"expires_at"`
	RetentionDays   int               `json:"retention_days"`
	Content         string            `json:"content,omitempty"`
	Metadata        map[string]string `json:"metadata,omitempty"`
	Status          RecordStatus      `json:"status"`
	PurgedAt        *time.Time        `json:"purged_at,omitempty"`
	DeletionBatchID string            `json:"deletion_batch_id,omitempty"`
}

func (r Record) IsExpired(now time.Time) bool {
	return r.Status == RecordActive && !r.ExpiresAt.After(now)
}

type HoldStatus string

const (
	HoldActive   HoldStatus = "active"
	HoldReleased HoldStatus = "released"
)

// LegalHold prevents cleanup from purging one record until it is released.
type LegalHold struct {
	ID         string     `json:"id"`
	RecordID   string     `json:"record_id"`
	Reason     string     `json:"reason"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	Status     HoldStatus `json:"status"`
	ReleasedAt *time.Time `json:"released_at,omitempty"`
	ReleasedBy string     `json:"released_by,omitempty"`
}

type BatchStatus string

const (
	BatchRunning   BatchStatus = "running"
	BatchCompleted BatchStatus = "completed"
	BatchFailed    BatchStatus = "failed"
)

// DeletionBatch is the durable record of one batch of expired records.
type DeletionBatch struct {
	ID               string       `json:"id"`
	StartedAt        time.Time    `json:"started_at"`
	CompletedAt      *time.Time   `json:"completed_at,omitempty"`
	Status           BatchStatus  `json:"status"`
	RecordIDs        []string     `json:"record_ids"`
	PurgedCounts     map[Kind]int `json:"purged_counts"`
	CacheInvalidated bool         `json:"cache_invalidated"`
	CacheVerified    bool         `json:"cache_verified"`
	Error            string       `json:"error,omitempty"`
}

type CleanupResult struct {
	StartedAt   time.Time       `json:"started_at"`
	CompletedAt time.Time       `json:"completed_at"`
	Batches     []DeletionBatch `json:"batches"`
	PurgedCount int             `json:"purged_count"`
	SkippedHeld int             `json:"skipped_held"`
}

type AuditEvent struct {
	Seq       int64          `json:"seq"`
	ID        string         `json:"id"`
	At        time.Time      `json:"at"`
	Action    string         `json:"action"`
	Actor     string         `json:"actor"`
	Outcome   string         `json:"outcome"`
	RecordIDs []string       `json:"record_ids,omitempty"`
	BatchID   string         `json:"batch_id,omitempty"`
	HoldID    string         `json:"hold_id,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
}

// ArchiveEntry is the read-only projection shown by the archive page.
type ArchiveEntry struct {
	ID               string            `json:"id"`
	Kind             Kind              `json:"kind"`
	SubjectID        string            `json:"subject_id,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
	ExpiresAt        time.Time         `json:"expires_at"`
	RetentionDays    int               `json:"retention_days"`
	Status           RecordStatus      `json:"status"`
	PurgedAt         *time.Time        `json:"purged_at,omitempty"`
	DeletionBatchID  string            `json:"deletion_batch_id,omitempty"`
	ContentAvailable bool              `json:"content_available"`
	Metadata         map[string]string `json:"metadata,omitempty"`
	ActiveHolds      []LegalHold       `json:"active_holds,omitempty"`
}

type CreateRecordRequest struct {
	ID        string            `json:"id"`
	Kind      Kind              `json:"kind"`
	SubjectID string            `json:"subject_id"`
	CreatedAt string            `json:"created_at"`
	Content   string            `json:"content"`
	Metadata  map[string]string `json:"metadata"`
}

type CreateHoldRequest struct {
	RecordID  string `json:"record_id"`
	Reason    string `json:"reason"`
	CreatedBy string `json:"created_by"`
}

type ReleaseHoldRequest struct {
	ReleasedBy string `json:"released_by"`
}

func newID(prefix string) (string, error) {
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate %s id: %w", prefix, err)
	}
	return prefix + "_" + hex.EncodeToString(random), nil
}
