// Package curve 维护健康度恢复曲线的 JSON 文件。
// 页面的曲线查询直接读取该文件对应的存储快照，保证曲线可核对、可落盘。
package curve

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Point 是恢复曲线上的一个评估点。
type Point struct {
	Seq               int64     `json:"seq"`
	Time              time.Time `json:"time"`
	Phase             string    `json:"phase"`
	Health            float64   `json:"health"`
	SuccessRate       float64   `json:"success_rate"`
	TTFTp50MS         float64   `json:"ttft_p50_ms"`
	TTFTp95MS         float64   `json:"ttft_p95_ms"`
	WindowSamples     int       `json:"window_samples"`
	WindowRateLimited int       `json:"window_rate_limited"`
	WindowStructural  int       `json:"window_structural"`
	TrafficPercent    int       `json:"traffic_percent"`
	RecoverySeconds   *float64  `json:"recovery_seconds,omitempty"`
}

// Event 记录一次完整的故障→恢复事件及恢复时间。
type Event struct {
	ID              string    `json:"id"`
	Kind            string    `json:"kind"`
	StartedAt       time.Time `json:"started_at"`
	RecoveredAt     time.Time `json:"recovered_at"`
	RecoverySeconds float64   `json:"recovery_seconds"`
	FailedSamples   int       `json:"failed_samples"`
	FirstFailureSeq int64     `json:"first_failure_seq"`
	FirstSuccessSeq int64     `json:"first_success_seq"`
	CreatedAt       time.Time `json:"created_at"`
}

// Document 是 recovery_curve.json 的根结构。
type Document struct {
	Endpoint  string    `json:"endpoint"`
	UpdatedAt time.Time `json:"updated_at"`
	Points    []Point   `json:"points"`
	Events    []Event   `json:"recovery_events"`
}

// Store 负责曲线文档的内存快照与 JSON 文件持久化。
type Store struct {
	mu        sync.Mutex
	path      string
	maxPoints int
	doc       Document
}

// NewStore 打开或初始化 curvePath 对应的 JSON 文件。
func NewStore(curvePath, endpoint string, maxPoints int) (*Store, error) {
	if maxPoints <= 0 {
		maxPoints = 2000
	}
	s := &Store{path: curvePath, maxPoints: maxPoints}
	if raw, err := os.ReadFile(curvePath); err == nil {
		if err := json.Unmarshal(raw, &s.doc); err != nil {
			return nil, fmt.Errorf("解析恢复曲线文件 %s: %w", curvePath, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("读取恢复曲线文件 %s: %w", curvePath, err)
	} else {
		s.doc = Document{Endpoint: endpoint, Points: []Point{}, Events: []Event{}}
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	}
	if s.doc.Points == nil {
		s.doc.Points = []Point{}
	}
	if s.doc.Events == nil {
		s.doc.Events = []Event{}
	}
	if s.doc.Endpoint == "" {
		s.doc.Endpoint = endpoint
	}
	return s, nil
}

// Path 返回 JSON 文件路径。
func (s *Store) Path() string { return s.path }

// AppendPoint 追加一个曲线点并原子落盘。
func (s *Store) AppendPoint(p Point) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.doc.Points = append(s.doc.Points, p)
	if len(s.doc.Points) > s.maxPoints {
		s.doc.Points = s.doc.Points[len(s.doc.Points)-s.maxPoints:]
	}
	s.doc.UpdatedAt = time.Now().UTC()
	return s.persistLocked()
}

// AddEvent 追加一次恢复事件并原子落盘。
func (s *Store) AddEvent(e Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now().UTC()
	}
	if e.Kind == "" {
		e.Kind = "recovery"
	}
	s.doc.Events = append(s.doc.Events, e)
	s.doc.UpdatedAt = time.Now().UTC()
	return s.persistLocked()
}

// Snapshot 返回文档的深拷贝，供查询接口使用。
func (s *Store) Snapshot() Document {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.doc
	out.Points = append([]Point(nil), s.doc.Points...)
	out.Events = append([]Event(nil), s.doc.Events...)
	return out
}

// persistLocked 以“临时文件 + 原子重命名”方式写入 JSON。
func (s *Store) persistLocked() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建数据目录 %s: %w", dir, err)
	}
	raw, err := json.MarshalIndent(s.doc, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".recovery-curve-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入临时文件: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("原子替换 %s: %w", s.path, err)
	}
	return nil
}
