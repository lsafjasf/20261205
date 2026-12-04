// Package routing 用 JSON 文件维护新请求路由与健康恢复后的逐步放量策略。
// routing.json 是路由事实来源：放量控制器写入阶段进度，代理按其中的
// traffic_percent 对新请求做确定性分流，外部修改文件也会被自动重载。
package routing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Endpoint 是路由目标端点。
type Endpoint struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Path    string `json:"path"`
	Role    string `json:"role"` // candidate（受监控恢复端点）| fallback（稳定基线）
	Enabled bool   `json:"enabled"`
	Weight  int    `json:"weight"`
}

// Stage 是一个放量阶段。
type Stage struct {
	Name         string  `json:"name"`
	Percent      int     `json:"percent"`
	DwellSeconds float64 `json:"dwell_seconds"`
}

// HistoryEntry 记录一次放量/回退/手动调整。
type HistoryEntry struct {
	At          time.Time `json:"at"`
	FromPercent int       `json:"from_percent"`
	ToPercent   int       `json:"to_percent"`
	Reason      string    `json:"reason"`
	Stage       string    `json:"stage,omitempty"`
}

// RampState 是当前放量状态。
type RampState struct {
	Mode           string         `json:"mode"`  // auto | manual
	Phase          string         `json:"phase"` // idle | confirming | ramping | complete | rolled_back | manual
	Armed          bool           `json:"armed"`
	StageIndex     int            `json:"stage_index"` // -1 表示尚未进入任何阶段
	TrafficPercent int            `json:"traffic_percent"`
	HoldPercent    int            `json:"hold_percent"`
	ConfirmSeconds float64        `json:"confirm_seconds"`
	RecoveredAt    *time.Time     `json:"recovered_at,omitempty"`
	StageEnteredAt *time.Time     `json:"stage_entered_at,omitempty"`
	History        []HistoryEntry `json:"history"`
}

// Route 描述一条路径的分流规则。
type Route struct {
	Name              string `json:"name"`
	MatchPath         string `json:"match_path"`
	Method            string `json:"method"`
	Strategy          string `json:"strategy"`
	CandidateEndpoint string `json:"candidate_endpoint"`
	FallbackEndpoint  string `json:"fallback_endpoint"`
}

// Config 是 routing.json 的根结构。
type Config struct {
	Version     int        `json:"version"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Strategy    string     `json:"strategy"`
	HoldPercent int        `json:"hold_percent"`
	Stages      []Stage    `json:"stages"`
	Ramp        RampState  `json:"ramp"`
	Endpoints   []Endpoint `json:"endpoints"`
	Routes      []Route    `json:"routes"`
}

// RecoveryInfo 是监控层在故障恢复时传给放量控制器的信息。
type RecoveryInfo struct {
	RecoveredAt     time.Time
	RecoverySeconds float64
	FailedSamples   int
}

// DefaultConfig 构造指向本地 mock 的默认路由配置。
// fast 为 true 时使用亚秒级确认/驻留时间，便于测试与演示。
func DefaultConfig(mockBase string, fast bool) Config {
	confirm := 2.0
	dwell := 2.0
	if fast {
		confirm = 0.3
		dwell = 0.5
	}
	return Config{
		Version:     1,
		UpdatedAt:   time.Now().UTC(),
		Strategy:    "percent_split",
		HoldPercent: 0,
		Stages: []Stage{
			{Name: "canary-10", Percent: 10, DwellSeconds: dwell},
			{Name: "canary-25", Percent: 25, DwellSeconds: dwell},
			{Name: "canary-50", Percent: 50, DwellSeconds: dwell},
			{Name: "full-100", Percent: 100, DwellSeconds: 0},
		},
		Ramp: RampState{
			Mode:           "auto",
			Phase:          "idle",
			Armed:          false,
			StageIndex:     -1,
			TrafficPercent: 0,
			HoldPercent:    0,
			ConfirmSeconds: confirm,
			History: []HistoryEntry{{
				At: time.Now().UTC(), FromPercent: 0, ToPercent: 0,
				Reason: "路由文件初始化：故障恢复前新请求全部走稳定基线",
			}},
		},
		Endpoints: []Endpoint{
			{
				ID: "candidate", Name: "本地 Mock 模型端点（受监控，故障剧本）",
				BaseURL: mockBase, Path: "/v1/chat/completions", Role: "candidate",
				Enabled: true, Weight: 1,
			},
			{
				ID: "stable", Name: "本地 Mock 稳定基线端点",
				BaseURL: mockBase, Path: "/stable/v1/chat/completions", Role: "fallback",
				Enabled: true, Weight: 1,
			},
		},
		Routes: []Route{{
			Name:              "chat-completions",
			MatchPath:         "/v1/chat/completions",
			Method:            "POST",
			Strategy:          "percent_split",
			CandidateEndpoint: "candidate",
			FallbackEndpoint:  "stable",
		}},
	}
}

// Store 管理 routing.json 的读取、热重载与原子更新。
type Store struct {
	mu      sync.RWMutex
	path    string
	cfg     Config
	modTime time.Time
}

// NewStore 打开路由文件；不存在时用 seed 初始化。
func NewStore(path string, seed Config) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(raw, &s.cfg); err != nil {
			return nil, fmt.Errorf("解析路由文件 %s: %w", path, err)
		}
		if info, statErr := os.Stat(path); statErr == nil {
			s.modTime = info.ModTime()
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("读取路由文件 %s: %w", path, err)
	} else {
		s.cfg = seed
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
		if info, statErr := os.Stat(path); statErr == nil {
			s.modTime = info.ModTime()
		}
	}
	if s.cfg.Stages == nil {
		s.cfg.Stages = seed.Stages
	}
	if s.cfg.Ramp.History == nil {
		s.cfg.Ramp.History = []HistoryEntry{}
	}
	return s, nil
}

// Path 返回路由 JSON 文件路径。
func (s *Store) Path() string { return s.path }

// Get 返回当前配置副本。
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConfig(s.cfg)
}

// ReloadIfChanged 在文件被外部修改时重新加载。
func (s *Store) ReloadIfChanged() (bool, error) {
	info, err := os.Stat(s.path)
	if err != nil {
		return false, err
	}
	s.mu.RLock()
	unchanged := !info.ModTime().After(s.modTime)
	s.mu.RUnlock()
	if unchanged {
		return false, nil
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return false, err
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return false, fmt.Errorf("重新加载路由文件失败: %w", err)
	}
	s.mu.Lock()
	s.cfg = cfg
	s.modTime = info.ModTime()
	s.mu.Unlock()
	return true, nil
}

// Update 在锁内修改配置并原子落盘，返回更新后的副本。
func (s *Store) Update(fn func(*Config)) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.cfg)
	s.cfg.UpdatedAt = time.Now().UTC()
	if err := s.persistLocked(); err != nil {
		return Config{}, err
	}
	if info, err := os.Stat(s.path); err == nil {
		s.modTime = info.ModTime()
	}
	return cloneConfig(s.cfg), nil
}

func (s *Store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("创建数据目录: %w", err)
	}
	raw, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".routing-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}

func cloneConfig(c Config) Config {
	c.Stages = append([]Stage(nil), c.Stages...)
	c.Endpoints = append([]Endpoint(nil), c.Endpoints...)
	c.Routes = append([]Route(nil), c.Routes...)
	c.Ramp.History = append([]HistoryEntry(nil), c.Ramp.History...)
	if c.Ramp.RecoveredAt != nil {
		t := *c.Ramp.RecoveredAt
		c.Ramp.RecoveredAt = &t
	}
	if c.Ramp.StageEnteredAt != nil {
		t := *c.Ramp.StageEnteredAt
		c.Ramp.StageEnteredAt = &t
	}
	return c
}
