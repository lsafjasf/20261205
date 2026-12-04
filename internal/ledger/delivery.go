package ledger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type DeliveryTarget struct {
	Outcome       Outcome    `json:"outcome"`
	Permission    Permission `json:"permission"`
	Path          string     `json:"path"`
	Written       bool       `json:"written"`
	Duplicate     bool       `json:"duplicate,omitempty"`
	RecordID      string     `json:"record_id"`
	RecordsInFile int        `json:"records_in_file,omitempty"`
	Reason        string     `json:"reason,omitempty"`
}

type DeliveryResult struct {
	Record    Settlement       `json:"record"`
	Delivered []DeliveryTarget `json:"delivered"`
	Skipped   []DeliveryTarget `json:"skipped"`
}

type JSONArraySink struct {
	mu      sync.Mutex
	path    string
	records []Settlement
}

func NewJSONArraySink(path string) (*JSONArraySink, error) {
	sink := &JSONArraySink{path: path, records: make([]Settlement, 0)}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return sink, nil
		}
		return nil, err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &sink.records); err != nil {
			return nil, fmt.Errorf("decode settlement JSON %s: %w", path, err)
		}
	}
	return sink, nil
}

func (s *JSONArraySink) Append(record Settlement) (bool, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.records {
		if existing.ID == record.ID {
			return false, len(s.records), nil
		}
	}
	s.records = append(s.records, record)
	data, err := json.MarshalIndent(s.records, "", "  ")
	if err != nil {
		return false, len(s.records), err
	}
	data = append(data, '\n')

	directory := filepath.Dir(s.path)
	temp, err := os.CreateTemp(directory, "."+filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return false, len(s.records), err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return false, len(s.records), err
	}
	if err := temp.Chmod(0o644); err != nil {
		_ = temp.Close()
		return false, len(s.records), err
	}
	if err := temp.Close(); err != nil {
		return false, len(s.records), err
	}
	if err := os.Rename(tempName, s.path); err != nil {
		return false, len(s.records), err
	}
	return true, len(s.records), nil
}

func (s *JSONArraySink) Records() []Settlement {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := make([]Settlement, len(s.records))
	copy(records, s.records)
	return records
}

type DeliveryRouter struct {
	dir   string
	mu    sync.Mutex
	sinks map[Outcome]*JSONArraySink
}

func NewDeliveryRouter(dir string) (*DeliveryRouter, error) {
	if err := os.MkdirAll(filepath.Join(dir, "settlements"), 0o755); err != nil {
		return nil, err
	}
	router := &DeliveryRouter{dir: dir, sinks: make(map[Outcome]*JSONArraySink)}
	for _, outcome := range []Outcome{OutcomeSuccess, OutcomeFailed, OutcomeCanceled, OutcomeDegraded} {
		path := router.FilePath(outcome)
		sink, err := NewJSONArraySink(path)
		if err != nil {
			return nil, err
		}
		router.sinks[outcome] = sink
	}
	return router, nil
}

func (r *DeliveryRouter) FilePath(outcome Outcome) string {
	return filepath.Join(r.dir, "settlements", string(outcome)+".json")
}

func (r *DeliveryRouter) Deliver(principal Principal, record Settlement) (DeliveryResult, error) {
	result := DeliveryResult{Record: record, Delivered: make([]DeliveryTarget, 0), Skipped: make([]DeliveryTarget, 0)}
	permission := SettlementPermission(record.Outcome)
	target := DeliveryTarget{
		Outcome:    record.Outcome,
		Permission: permission,
		Path:       r.FilePath(record.Outcome),
		RecordID:   record.ID,
	}

	if !CanDeliverSettlement(principal, record.Outcome) {
		target.Reason = "permission_denied"
		result.Skipped = append(result.Skipped, target)
		return result, nil
	}

	r.mu.Lock()
	sink := r.sinks[record.Outcome]
	r.mu.Unlock()
	added, count, err := sink.Append(record)
	if err != nil {
		return result, err
	}
	target.Written = true
	target.Duplicate = !added
	target.RecordsInFile = count
	result.Delivered = append(result.Delivered, target)
	return result, nil
}

func (r *DeliveryRouter) Records(outcome Outcome) []Settlement {
	r.mu.Lock()
	sink := r.sinks[outcome]
	r.mu.Unlock()
	if sink == nil {
		return nil
	}
	return sink.Records()
}
