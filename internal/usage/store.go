package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var ErrExportNotFound = errors.New("导出不存在")

type Store struct {
	mu       sync.Mutex
	root     string
	usage    []Event
	late     []Event
	lateDesc string
	calibers []CaliberVersion
	exports  []ExportRecord
	now      func() time.Time
}

type DataSnapshot struct {
	Tenant   TenantInfo
	Usage    []Event
	Late     []Event
	Calibers []CaliberVersion
	Exports  []ExportRecord
}

func NewStore(root string) (*Store, error) {
	return NewStoreWithClock(root, time.Now)
}

func NewStoreWithClock(root string, now func() time.Time) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(root, "exports"), 0o755); err != nil {
		return nil, fmt.Errorf("创建导出目录: %w", err)
	}
	s := &Store{root: root, now: now}

	var usageFile EventsFile
	if err := readJSONFile(filepath.Join(root, "usage_events.json"), &usageFile); err != nil {
		return nil, err
	}
	s.usage = usageFile.Events

	var lateFile LateFile
	latePath := filepath.Join(root, "late_events.json")
	if err := readJSONFile(latePath, &lateFile); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	} else {
		s.late = lateFile.Events
		s.lateDesc = lateFile.Description
	}

	var caliberFile CaliberFile
	if err := readJSONFile(filepath.Join(root, "caliber_versions.json"), &caliberFile); err != nil {
		return nil, err
	}
	s.calibers = caliberFile.Versions
	if len(s.calibers) == 0 {
		return nil, ErrNoCaliber
	}
	sort.Slice(s.calibers, func(i, j int) bool {
		return s.calibers[i].EffectiveFrom.Before(s.calibers[j].EffectiveFrom)
	})

	var index fileExportIndex
	if err := readJSONFile(filepath.Join(root, "exports", "index.json"), &index); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	s.exports = index.Exports
	return s, nil
}

type fileExportIndex struct {
	Schema    string         `json:"schema"`
	UpdatedAt time.Time      `json:"updatedAt"`
	Exports   []ExportRecord `json:"exports"`
}

func readJSONFile(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("解析 %s: %w", path, err)
	}
	return nil
}

func (s *Store) Snapshot(tenantID string) DataSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	usage := make([]Event, 0, len(s.usage))
	for _, e := range s.usage {
		if e.TenantID == tenantID {
			usage = append(usage, e.clone())
		}
	}
	late := make([]Event, 0, len(s.late))
	for _, e := range s.late {
		if e.TenantID == tenantID {
			late = append(late, e.clone())
		}
	}
	calibers := make([]CaliberVersion, len(s.calibers))
	copy(calibers, s.calibers)
	exports := make([]ExportRecord, 0, len(s.exports))
	for _, record := range s.exports {
		if record.TenantID == tenantID {
			exports = append(exports, cloneExportRecord(record))
		}
	}
	sort.Slice(exports, func(i, j int) bool {
		return exports[i].GeneratedAt.After(exports[j].GeneratedAt)
	})
	return DataSnapshot{
		Tenant:   TenantInfoFor(tenantID),
		Usage:    usage,
		Late:     late,
		Calibers: calibers,
		Exports:  exports,
	}
}

func cloneExportRecord(r ExportRecord) ExportRecord {
	r.LateEventIDs = append([]string(nil), r.LateEventIDs...)
	return r
}

func (s *Store) AddLateEvent(event Event) (Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if event.TenantID == "" || event.ID == "" {
		return Event{}, errors.New("迟到事件缺少租户或事件 ID")
	}
	if event.ReceivedAt.IsZero() {
		event.ReceivedAt = s.now().UTC()
	}
	event.Late = true
	s.late = append(s.late, event)
	if err := s.saveLateFile(); err != nil {
		s.late = s.late[:len(s.late)-1]
		return Event{}, err
	}
	return event, nil
}

func (s *Store) saveLateFile() error {
	payload := LateFile{
		Schema:      "usage-late-events/v1",
		Description: s.lateDesc,
		Events:      s.late,
	}
	return writeJSONAtomic(filepath.Join(s.root, "late_events.json"), payload, 0o644)
}

func (s *Store) ExportFile(tenantID, exportID, format string) ([]byte, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var record *ExportRecord
	for i := range s.exports {
		if s.exports[i].ID == exportID && s.exports[i].TenantID == tenantID {
			record = &s.exports[i]
			break
		}
	}
	if record == nil {
		return nil, "", ErrExportNotFound
	}
	var relative string
	var extension string
	switch format {
	case "json":
		relative = record.JSONFile
		extension = "json"
	case "csv":
		relative = record.CSVFile
		extension = "csv"
	default:
		return nil, "", fmt.Errorf("不支持的导出格式 %q", format)
	}
	path := filepath.Join(s.root, filepath.FromSlash(relative))
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "", ErrExportNotFound
		}
		return nil, "", err
	}
	filename := fmt.Sprintf("%s.%s", record.ID, extension)
	return data, filename, nil
}

func writeJSONAtomic(path string, value any, perm os.FileMode) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	if err := file.Chmod(perm); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
