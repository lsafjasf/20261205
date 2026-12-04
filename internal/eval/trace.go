package eval

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"citeguard/internal/domain"
)

// Tracer 以追加方式维护 citation-trace.jsonl 审计事件，支撑可追溯保留。
type Tracer struct {
	path  string
	runID string
	mu    sync.Mutex
	seq   int
	f     *os.File
}

// NewTracer 打开（不存在则创建）审计日志。
func NewTracer(artDir, runID string) (*Tracer, error) {
	if err := os.MkdirAll(artDir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(artDir, "citation-trace.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return &Tracer{path: path, runID: runID, f: f}, nil
}

// Log 追加一条事件。
func (t *Tracer) Log(kind string, payload map[string]any) error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seq++
	ev := domain.TraceEvent{Timestamp: time.Now().UTC(), RunID: t.runID, Seq: t.seq, Type: kind, Payload: payload}
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if _, err := t.f.Write(append(line, '\n')); err != nil {
		return err
	}
	return nil
}

// Close 关闭日志文件。
func (t *Tracer) Close() error {
	if t == nil || t.f == nil {
		return nil
	}
	return t.f.Close()
}

// ReadTrace 读取审计事件（供 HTTP 接口与校验使用）。
func ReadTrace(artDir string) ([]domain.TraceEvent, error) {
	path := filepath.Join(artDir, "citation-trace.jsonl")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []domain.TraceEvent{}, nil
		}
		return nil, err
	}
	defer f.Close()
	var events []domain.TraceEvent
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev domain.TraceEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		events = append(events, ev)
	}
	return events, scanner.Err()
}
