package store

import (
	"encoding/json"
	"os"
	"time"
)

// Audit event actions.
const (
	ActionRun              = "run"
	ActionRerun            = "rerun"
	ActionSampleUpdate     = "sample_update"
	ActionConfirm          = "manual_confirm"
	ActionConfirmProtected = "confirm_protected_skip"
	ActionRollback         = "version_rollback"
	ActionExport           = "export"
)

// Event is one immutable audit-trail entry persisted in audit.json.
type Event struct {
	At       time.Time       `json:"at"`
	Action   string          `json:"action"`
	Actor    string          `json:"actor,omitempty"`
	Combos   []string        `json:"combos,omitempty"`
	Version  int             `json:"version,omitempty"`
	FromHash string          `json:"fromHash,omitempty"`
	ToHash   string          `json:"toHash,omitempty"`
	Detail   string          `json:"detail,omitempty"`
	Extra    json.RawMessage `json:"extra,omitempty"`
}

// AppendEvent adds an entry to the JSON audit log (an append-only array).
// The caller must hold the store lock.
func (s *Store) AppendEvent(ev Event) error {
	events := []Event{}
	if data, err := os.ReadFile(s.path(auditFile)); err == nil {
		if err := json.Unmarshal(data, &events); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	events = append(events, ev)
	data, err := json.MarshalIndent(events, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.path(auditFile), data)
}

// LoadEvents reads the full audit trail.
func (s *Store) LoadEvents() ([]Event, error) {
	data, err := os.ReadFile(s.path(auditFile))
	if os.IsNotExist(err) {
		return []Event{}, nil
	}
	if err != nil {
		return nil, err
	}
	events := []Event{}
	if err := json.Unmarshal(data, &events); err != nil {
		return nil, err
	}
	return events, nil
}
