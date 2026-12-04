// Package storage 负责事件、版本留痕与攻击证据的 JSON 持久化。
//
// 所有写操作都采用“临时文件 + 原子重命名”，避免半写文件。
// 已确认攻击证据及其来源事件受不可变保护：任何修改/撤销尝试都会
// 返回 ErrEvidenceImmutable，原文件内容保持不变。
package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"secfeed/internal/model"
)

var (
	// ErrEvidenceImmutable 表示目标事件已被确认为攻击证据，禁止覆盖或撤销。
	ErrEvidenceImmutable = errors.New("storage: 事件已确认为攻击证据，不可覆盖或撤销")
	// ErrNotFound 表示目标记录不存在。
	ErrNotFound = errors.New("storage: 记录不存在")
)

const (
	eventsFile   = "events.json"
	versionsFile = "versions.json"
	evidenceFile = "evidence.json"
)

// Store 是基于 JSON 文件的并发安全存储。
type Store struct {
	mu       sync.RWMutex
	dir      string
	events   []model.Event
	versions []model.VersionRecord
	evidence []model.Evidence
}

// Open 打开（不存在则初始化）数据目录并加载全部 JSON 文件。
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	if err := readJSON(filepath.Join(s.dir, eventsFile), &s.events); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, versionsFile), &s.versions); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, evidenceFile), &s.evidence); err != nil {
		return err
	}
	for i := range s.evidence {
		s.evidence[i].Verified = s.verifyChecksum(s.evidence[i])
	}
	return nil
}

// Reset 清空内存与文件，仅供 seed / 测试使用。
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = nil
	s.versions = nil
	s.evidence = nil
	return s.persistLocked()
}

// Events 返回全部事件的副本。
func (s *Store) Events() []model.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneEvents(s.events)
}

// Versions 返回全部版本留痕的副本。
func (s *Store) Versions() []model.VersionRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.VersionRecord, len(s.versions))
	copy(out, s.versions)
	return out
}

// Evidence 返回全部已确认证据的副本（含重新校验结果）。
func (s *Store) Evidence() []model.Evidence {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Evidence, len(s.evidence))
	for i, ev := range s.evidence {
		ev.Verified = s.verifyChecksum(ev)
		out[i] = ev
	}
	return out
}

// GetEvent 按事件 ID 查找。
func (s *Store) GetEvent(eventID string) (model.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, ev := range s.events {
		if ev.EventID == eventID {
			return ev, nil
		}
	}
	return model.Event{}, ErrNotFound
}

// IsProtected 报告事件是否已被确认为攻击证据。
func (s *Store) IsProtected(eventID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.protectedLocked(eventID)
}

func (s *Store) protectedLocked(eventID string) bool {
	for _, ev := range s.evidence {
		if ev.EventID == eventID {
			return true
		}
	}
	return false
}

// AppendEvent 新增一条事件。事件 ID 已存在时返回错误，绝不覆盖。
func (s *Store) AppendEvent(ev model.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.events {
		if existing.EventID == ev.EventID {
			return fmt.Errorf("storage: 事件 %s 已存在，禁止覆盖", ev.EventID)
		}
	}
	s.events = append(s.events, ev)
	return s.persistLocked()
}

// AppendVersion 追加一条版本留痕（append-only）。
func (s *Store) AppendVersion(rec model.VersionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.versions = append(s.versions, rec)
	return s.persistLocked()
}

// RevokeEvent 撤销事件。若事件已确认为攻击证据则拒绝，原记录保持不变。
func (s *Store) RevokeEvent(eventID, operator, reason string, at time.Time) (model.Event, model.VersionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.protectedLocked(eventID) {
		return model.Event{}, model.VersionRecord{}, ErrEvidenceImmutable
	}
	idx := -1
	for i := range s.events {
		if s.events[i].EventID == eventID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return model.Event{}, model.VersionRecord{}, ErrNotFound
	}

	snapshot := s.events[idx]
	s.events[idx].Status = model.StatusRevoked
	s.events[idx].Version++

	rec := model.VersionRecord{
		VersionID:     "VER-" + randomID(),
		EventID:       eventID,
		CorrelationID: snapshot.CorrelationID,
		Action:        model.ActionRevoke,
		Timestamp:     at,
		Operator:      operator,
		Reason:        reason,
		Snapshot:      &snapshot,
	}
	s.versions = append(s.versions, rec)
	if err := s.persistLocked(); err != nil {
		return model.Event{}, model.VersionRecord{}, err
	}
	return s.events[idx], rec, nil
}

// ConfirmEvidence 将事件确认为攻击证据并固化快照与校验和。
func (s *Store) ConfirmEvidence(eventID, confirmedBy, reason string, at time.Time) (model.Evidence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var target model.Event
	found := false
	for _, ev := range s.events {
		if ev.EventID == eventID {
			target, found = ev, true
			break
		}
	}
	if !found {
		return model.Evidence{}, ErrNotFound
	}
	for _, existing := range s.evidence {
		if existing.EventID == eventID {
			return existing, nil
		}
	}

	evidence := model.Evidence{
		EvidenceID:    "EVD-" + randomID(),
		EventID:       eventID,
		CorrelationID: target.CorrelationID,
		ConfirmedAt:   at,
		ConfirmedBy:   confirmedBy,
		Reason:        reason,
		EventSnapshot: target,
	}
	evidence.Checksum = s.checksum(evidence)
	s.evidence = append(s.evidence, evidence)

	rec := model.VersionRecord{
		VersionID:     "VER-" + randomID(),
		EventID:       eventID,
		CorrelationID: target.CorrelationID,
		Action:        model.ActionConfirmEvidence,
		Timestamp:     at,
		Operator:      confirmedBy,
		Reason:        reason,
		Snapshot:      &target,
	}
	s.versions = append(s.versions, rec)

	if err := s.persistLocked(); err != nil {
		return model.Evidence{}, err
	}
	evidence.Verified = true
	return evidence, nil
}

// checksum 对证据快照计算 SHA-256，任何篡改都会导致 Verified=false。
func (s *Store) checksum(e model.Evidence) string {
	raw, _ := json.Marshal(struct {
		EvidenceID    string      `json:"evidence_id"`
		EventID       string      `json:"event_id"`
		CorrelationID string      `json:"correlation_id"`
		ConfirmedBy   string      `json:"confirmed_by"`
		Reason        string      `json:"reason"`
		EventSnapshot model.Event `json:"event_snapshot"`
	}{e.EvidenceID, e.EventID, e.CorrelationID, e.ConfirmedBy, e.Reason, e.EventSnapshot})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *Store) verifyChecksum(e model.Evidence) bool {
	return s.checksum(e) == e.Checksum
}

func (s *Store) persistLocked() error {
	if err := writeJSON(filepath.Join(s.dir, eventsFile), s.events); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, versionsFile), s.versions); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.dir, evidenceFile), s.evidence)
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("storage: 解析 %s 失败: %w", filepath.Base(path), err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func cloneEvents(in []model.Event) []model.Event {
	out := make([]model.Event, len(in))
	copy(out, in)
	return out
}

// SortedCorrelationIDs 返回稳定排序的关联 ID 列表。
func SortedCorrelationIDs(events []model.Event) []string {
	seen := map[string]bool{}
	for _, ev := range events {
		seen[ev.CorrelationID] = true
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
