// Package audit 维护只追加的策略审计日志。
// 审计记录可被硬删除，但任何回退操作都不得恢复已删除记录。
package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"
)

// 审计动作常量。
const (
	ActionSimulated   = "simulated"
	ActionApproved    = "approved"
	ActionRolledBack  = "rolled-back"
	ActionAuditDelete = "audit-record-deleted"
)

// Entry 是一条不可变的审计记录。
type Entry struct {
	ID       string         `json:"id"`
	Time     string         `json:"time"`
	Action   string         `json:"action"`
	Actor    string         `json:"actor"`
	PolicyID string         `json:"policyId,omitempty"`
	Detail   map[string]any `json:"detail,omitempty"`
}

// Log 是带内存索引的只追加审计日志。
type Log struct {
	mu      sync.Mutex
	path    string
	entries []Entry
	nextSeq int
}

// Open 读取磁盘上的审计日志；文件不存在时返回空日志。
func Open(path string) (*Log, error) {
	log := &Log{path: path, entries: make([]Entry, 0)}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			log.nextSeq = 1
			return log, nil
		}
		return nil, fmt.Errorf("读取审计日志失败: %w", err)
	}
	if len(data) == 0 {
		log.nextSeq = 1
		return log, nil
	}
	if err := json.Unmarshal(data, &log.entries); err != nil {
		return nil, fmt.Errorf("解析审计日志失败: %w", err)
	}
	log.recomputeSeqLocked()
	return log, nil
}

// recomputeSeqLocked 根据现存记录推导下一个序号，
// 保证硬删除后新记录不会复用已删除记录的 ID。
func (l *Log) recomputeSeqLocked() {
	maxSeq := 0
	for _, entry := range l.entries {
		var seq int
		if _, err := fmt.Sscanf(entry.ID, "audit-%d", &seq); err == nil && seq > maxSeq {
			maxSeq = seq
		}
	}
	l.nextSeq = maxSeq + 1
}

// Append 追加一条审计记录并落盘。
func (l *Log) Append(action, actor, policyID string, detail map[string]any) (Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	entry := Entry{
		ID:       fmt.Sprintf("audit-%d", l.nextSeq),
		Time:     time.Now().UTC().Format(time.RFC3339),
		Action:   action,
		Actor:    actor,
		PolicyID: policyID,
		Detail:   detail,
	}
	l.nextSeq++
	l.entries = append(l.entries, entry)
	if err := l.persistLocked(); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// Entries 返回当前全部审计记录的副本，按 ID 排序。
func (l *Log) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := append([]Entry(nil), l.entries...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Delete 硬删除一条审计记录。
// 删除本身会留下一条新的审计痕迹，但被删除的记录无法通过回退恢复。
func (l *Log) Delete(id, actor string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	index := -1
	for i := range l.entries {
		if l.entries[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return fmt.Errorf("审计记录 %s 不存在", id)
	}

	l.entries = append(l.entries[:index], l.entries[index+1:]...)
	if err := l.persistLocked(); err != nil {
		return err
	}

	tombstone := Entry{
		ID:     fmt.Sprintf("audit-%d", l.nextSeq),
		Time:   time.Now().UTC().Format(time.RFC3339),
		Action: ActionAuditDelete,
		Actor:  actor,
		Detail: map[string]any{"deletedRecordId": id},
	}
	l.nextSeq++
	l.entries = append(l.entries, tombstone)
	return l.persistLocked()
}

// DeletedIDs 返回日志中曾被硬删除的审计记录 ID。
// 回退逻辑必须跳过这些 ID，保证删除不可恢复。
func (l *Log) DeletedIDs() map[string]bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	deleted := make(map[string]bool)
	for _, entry := range l.entries {
		if entry.Action == ActionAuditDelete {
			if id, ok := entry.Detail["deletedRecordId"].(string); ok {
				deleted[id] = true
			}
		}
	}
	return deleted
}

func (l *Log) persistLocked() error {
	data, err := json.MarshalIndent(l.entries, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化审计日志失败: %w", err)
	}
	if err := os.WriteFile(l.path, data, 0o600); err != nil {
		return fmt.Errorf("写入审计日志失败: %w", err)
	}
	return nil
}
