package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type AuditLog struct {
	mu     sync.Mutex
	events []AuditEvent
	path   string
	file   *os.File
}

func NewAuditLog(path string) (*AuditLog, error) {
	audit := &AuditLog{path: path}
	if path == "" {
		return audit, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	audit.file = file
	return audit, nil
}

func (a *AuditLog) Append(event AuditEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if event.ID == "" {
		event.ID = defaultID("audit")
	}
	if event.At.IsZero() {
		event.At = time.Now().UTC()
	}
	a.events = append(a.events, event)
	if a.file == nil {
		return nil
	}
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = a.file.Write(data)
	return err
}

func (a *AuditLog) List() []AuditEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	events := make([]AuditEvent, len(a.events))
	copy(events, a.events)
	return events
}

func (a *AuditLog) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.file == nil {
		return nil
	}
	return a.file.Close()
}
