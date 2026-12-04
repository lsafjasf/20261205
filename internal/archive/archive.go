// Package archive 把流式更新事件与工具状态归档到本地 JSON 文件。
// 写入过程受互斥锁保护，并通过临时文件 + 重命名实现原子更新；
// 同一事件 ID 只归档一次，避免重复记录与重复播报。
package archive

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Event 是一条可归档的流式更新或工具状态记录。
type Event struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Status    string `json:"status,omitempty"`
	Text      string `json:"text,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// Archiver 管理单个归档文件的并发写入与去重。
type Archiver struct {
	mu     sync.Mutex
	path   string
	seen   map[string]struct{}
	events []Event
}

// New 打开 path 对应的归档文件；文件不存在时延迟创建。
func New(path string) (*Archiver, error) {
	archiver := &Archiver{
		path: path,
		seen: make(map[string]struct{}),
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return archiver, nil
		}
		return nil, fmt.Errorf("读取归档 %s: %w", path, err)
	}

	var events []Event
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &events); err != nil {
			return nil, fmt.Errorf("解析归档 %s: %w", path, err)
		}
	}
	for _, event := range events {
		archiver.seen[event.ID] = struct{}{}
	}
	archiver.events = events
	return archiver, nil
}

// Add 追加一条事件。重复 ID 返回 false 且不会写入，保证归档不重复。
func (a *Archiver) Add(event Event) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if event.ID == "" {
		return false, errors.New("归档事件缺少 id")
	}
	if _, ok := a.seen[event.ID]; ok {
		return false, nil
	}

	a.seen[event.ID] = struct{}{}
	a.events = append(a.events, event)
	if err := a.flushLocked(); err != nil {
		return false, err
	}
	return true, nil
}

// Events 返回当前归档内容的副本。
func (a *Archiver) Events() []Event {
	a.mu.Lock()
	defer a.mu.Unlock()

	out := make([]Event, len(a.events))
	copy(out, a.events)
	return out
}

func (a *Archiver) flushLocked() error {
	if err := os.MkdirAll(filepath.Dir(a.path), 0o755); err != nil {
		return fmt.Errorf("创建归档目录: %w", err)
	}

	raw, err := json.MarshalIndent(a.events, "", "  ")
	if err != nil {
		return fmt.Errorf("编码归档: %w", err)
	}

	tmp := a.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("写入归档临时文件: %w", err)
	}
	if err := os.Rename(tmp, a.path); err != nil {
		return fmt.Errorf("替换归档文件: %w", err)
	}
	return nil
}
