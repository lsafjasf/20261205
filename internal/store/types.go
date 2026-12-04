// Package store persists sessions, revision snapshots, conflicts and device
// operation logs in plain JSON files using only the Go 1.24 standard library.
package store

import (
	"time"

	"crossdevicesync/internal/session"
)

const maxSnapshotsPerSession = 64

// Operation is one entry of a device's operation log. EntryID is the
// idempotency key: re-sending the same operation never creates a duplicate.
type Operation struct {
	EntryID   string    `json:"entryId"`
	DeviceID  string    `json:"deviceId"`
	SessionID string    `json:"sessionId"`
	Action    string    `json:"action"`
	Detail    string    `json:"detail,omitempty"`
	At        time.Time `json:"at"`
}

// DeviceState holds the per-device last sync time and its deduplicated
// operation log. This structure is what lands in devices.json.
type DeviceState struct {
	DeviceID   string      `json:"deviceId"`
	LastSyncAt *time.Time  `json:"lastSyncAt,omitempty"`
	Operations []Operation `json:"operations"`
}

// Snapshot keeps a full session at one revision so stale device bases can
// still be used for three-way merges.
type Snapshot struct {
	Revision int64            `json:"revision"`
	Session  *session.Session `json:"session"`
}

type sessionsFile struct {
	Sessions  map[string]*session.Session    `json:"sessions"`
	Snapshots map[string][]*Snapshot         `json:"snapshots"`
	Conflicts map[string][]*session.Conflict `json:"conflicts"`
}

type devicesFile struct {
	Devices map[string]*DeviceState `json:"devices"`
}
