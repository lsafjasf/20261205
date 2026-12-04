package retention

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const schemaVersion = 1

type fileStore struct {
	dir         string
	policyPath  string
	recordsPath string
	holdsPath   string
	batchesPath string
	auditPath   string
	cachePath   string
}

type recordsFile struct {
	SchemaVersion int      `json:"schema_version"`
	Records       []Record `json:"records"`
}

type holdsFile struct {
	SchemaVersion int         `json:"schema_version"`
	Holds         []LegalHold `json:"holds"`
}

type batchesFile struct {
	SchemaVersion int             `json:"schema_version"`
	Batches       []DeletionBatch `json:"batches"`
}

func newFileStore(dir string) *fileStore {
	return &fileStore{
		dir:         dir,
		policyPath:  filepath.Join(dir, "policy.json"),
		recordsPath: filepath.Join(dir, "records.json"),
		holdsPath:   filepath.Join(dir, "legal_holds.json"),
		batchesPath: filepath.Join(dir, "deletion_batches.json"),
		auditPath:   filepath.Join(dir, "audit.jsonl"),
		cachePath:   filepath.Join(dir, "cache_mock.json"),
	}
}

func (f *fileStore) init() error {
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	return nil
}

func (f *fileStore) loadPolicy() (Policy, error) {
	policy := DefaultPolicy()
	found, err := readJSONFile(f.policyPath, &policy)
	if err != nil {
		return Policy{}, fmt.Errorf("read policy: %w", err)
	}
	if !found {
		if err := writeJSONAtomic(f.policyPath, policy); err != nil {
			return Policy{}, err
		}
	}
	if err := policy.Validate(); err != nil {
		return Policy{}, fmt.Errorf("invalid saved policy: %w", err)
	}
	return policy, nil
}

func (f *fileStore) savePolicy(policy Policy) error {
	return writeJSONAtomic(f.policyPath, policy)
}

func (f *fileStore) loadRecords() ([]Record, error) {
	var payload recordsFile
	found, err := readJSONFile(f.recordsPath, &payload)
	if err != nil {
		return nil, fmt.Errorf("read records: %w", err)
	}
	if !found {
		return []Record{}, nil
	}
	if payload.SchemaVersion != schemaVersion {
		return nil, fmt.Errorf("unsupported records schema version %d", payload.SchemaVersion)
	}
	return payload.Records, nil
}

func (f *fileStore) saveRecords(records []Record) error {
	return writeJSONAtomic(f.recordsPath, recordsFile{
		SchemaVersion: schemaVersion,
		Records:       records,
	})
}

func (f *fileStore) loadHolds() ([]LegalHold, error) {
	var payload holdsFile
	found, err := readJSONFile(f.holdsPath, &payload)
	if err != nil {
		return nil, fmt.Errorf("read legal holds: %w", err)
	}
	if !found {
		return []LegalHold{}, nil
	}
	if payload.SchemaVersion != schemaVersion {
		return nil, fmt.Errorf("unsupported legal holds schema version %d", payload.SchemaVersion)
	}
	return payload.Holds, nil
}

func (f *fileStore) saveHolds(holds []LegalHold) error {
	return writeJSONAtomic(f.holdsPath, holdsFile{
		SchemaVersion: schemaVersion,
		Holds:         holds,
	})
}

func (f *fileStore) loadBatches() ([]DeletionBatch, error) {
	var payload batchesFile
	found, err := readJSONFile(f.batchesPath, &payload)
	if err != nil {
		return nil, fmt.Errorf("read deletion batches: %w", err)
	}
	if !found {
		return []DeletionBatch{}, nil
	}
	if payload.SchemaVersion != schemaVersion {
		return nil, fmt.Errorf("unsupported deletion batches schema version %d", payload.SchemaVersion)
	}
	return payload.Batches, nil
}

func (f *fileStore) saveBatches(batches []DeletionBatch) error {
	return writeJSONAtomic(f.batchesPath, batchesFile{
		SchemaVersion: schemaVersion,
		Batches:       batches,
	})
}

func (f *fileStore) appendAudit(event AuditEvent) error {
	line, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode audit event: %w", err)
	}
	line = append(line, '\n')

	file, err := os.OpenFile(f.auditPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open audit log: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(line); err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync audit log: %w", err)
	}
	return nil
}

func (f *fileStore) lastAuditSeq() (int64, error) {
	file, err := os.Open(f.auditPath)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("open audit log: %w", err)
	}
	defer file.Close()

	var last int64
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		var event AuditEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			continue
		}
		if event.Seq > last {
			last = event.Seq
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("scan audit log: %w", err)
	}
	return last, nil
}

func (f *fileStore) readAudit(limit int) ([]AuditEvent, error) {
	if limit <= 0 {
		return []AuditEvent{}, nil
	}
	file, err := os.Open(f.auditPath)
	if errors.Is(err, os.ErrNotExist) {
		return []AuditEvent{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open audit log: %w", err)
	}
	defer file.Close()

	events := make([]AuditEvent, 0, limit)
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		var event AuditEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			continue
		}
		if len(events) == limit {
			copy(events, events[1:])
			events[len(events)-1] = event
		} else {
			events = append(events, event)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan audit log: %w", err)
	}
	return events, nil
}

func readJSONFile(path string, destination any) (bool, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 32<<20))
	if err := decoder.Decode(destination); err != nil {
		return false, err
	}
	return true, nil
}

func writeJSONAtomic(path string, value any) error {
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", filepath.Base(path), err)
	}
	payload = append(payload, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create directory for %s: %w", path, err)
	}
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %s: %w", path, err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return fmt.Errorf("secure temporary file for %s: %w", path, err)
	}
	if _, err := temp.Write(payload); err != nil {
		temp.Close()
		return fmt.Errorf("write temporary file for %s: %w", path, err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync temporary file for %s: %w", path, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary file for %s: %w", path, err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
