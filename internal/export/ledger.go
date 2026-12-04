// Package export implements call-chain audit exports with full and
// incremental versions. Each version snapshots a sequence watermark,
// masks sensitive fields with hash correlation, aggregates chains and
// persists a bundle plus a manifest that records the incremental range
// and the masked-field inventory.
package export

import (
	"fmt"
	"path/filepath"
	"sync"

	"audit-export/internal/atomicx"
	"audit-export/internal/audit"
)

// Ledger is the append-only record of export receipts (versions and
// their incremental ranges) persisted to export_ledger.json.
type Ledger struct {
	mu      sync.Mutex
	path    string
	records []audit.ExportReceipt
}

// OpenLedger loads the ledger from dataDir/export_ledger.json.
func OpenLedger(dataDir string) (*Ledger, error) {
	l := &Ledger{path: filepath.Join(dataDir, "export_ledger.json")}
	if atomicx.FileExists(l.path) {
		if err := atomicx.ReadJSON(l.path, &l.records); err != nil {
			return nil, fmt.Errorf("load export ledger: %w", err)
		}
	}
	return l, nil
}

// Path returns the ledger file path.
func (l *Ledger) Path() string { return l.path }

// NextVersion returns the next monotonic export version number.
func (l *Ledger) NextVersion() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	max := 0
	for _, r := range l.records {
		if r.Version > max {
			max = r.Version
		}
	}
	return max + 1
}

// Append persists a receipt to the ledger.
func (l *Ledger) Append(receipt audit.ExportReceipt) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, receipt)
	return atomicx.WriteJSON(l.path, l.records)
}

// List returns all receipts in version order.
func (l *Ledger) List() []audit.ExportReceipt {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]audit.ExportReceipt, len(l.records))
	copy(out, l.records)
	return out
}

// Get returns the receipt for exportID.
func (l *Ledger) Get(exportID string) (audit.ExportReceipt, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.records {
		if r.ExportID == exportID {
			return r, true
		}
	}
	return audit.ExportReceipt{}, false
}

// Latest returns the highest-version receipt.
func (l *Ledger) Latest() (audit.ExportReceipt, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.records) == 0 {
		return audit.ExportReceipt{}, false
	}
	return l.records[len(l.records)-1], true
}
