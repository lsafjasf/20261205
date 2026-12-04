package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Store 误报工单、规则与例外的存储，复核记录和补充上下文同步落盘到 JSON 文件。
type Store struct {
	mu     sync.Mutex
	dir    string
	Cases  []*FalsePositiveCase `json:"cases"`
	Rules  []Rule               `json:"rules"`
	Except []Exception          `json:"exceptions"`
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) casesFile() string { return filepath.Join(s.dir, "cases.json") }
func (s *Store) rulesFile() string { return filepath.Join(s.dir, "rules.json") }

// Load 从 JSON 文件恢复状态；文件不存在时使用默认规则并留空工单。
func (s *Store) Load() error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	if data, err := os.ReadFile(s.casesFile()); err == nil {
		if err := json.Unmarshal(data, s); err != nil {
			return fmt.Errorf("parse cases: %w", err)
		}
	}
	if data, err := os.ReadFile(s.rulesFile()); err == nil {
		var rs struct {
			Rules      []Rule      `json:"rules"`
			Exceptions []Exception `json:"exceptions"`
		}
		if err := json.Unmarshal(data, &rs); err != nil {
			return fmt.Errorf("parse rules: %w", err)
		}
		s.Rules, s.Except = rs.Rules, rs.Exceptions
	}
	if len(s.Rules) == 0 {
		s.Rules = DefaultRules()
	}
	return s.saveLocked()
}

// SeedCases 用 mock 样例与 Analyzer 生成误报工单（仅当工单为空时）。
func (s *Store) SeedCases(samples []ClassificationSample, a *Analyzer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Cases) > 0 {
		return
	}
	now := time.Now()
	for i, sample := range samples {
		cat, reason := a.Classify(sample)
		s.Cases = append(s.Cases, &FalsePositiveCase{
			ID:        fmt.Sprintf("FP-%04d", i+1),
			Sample:    sample,
			Category:  cat,
			Reason:    reason,
			Status:    StatusPending,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	_ = s.saveLocked()
}

func (s *Store) findLocked(id string) *FalsePositiveCase {
	for _, c := range s.Cases {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// Snapshot 返回工单列表的只读快照。
func (s *Store) Snapshot() []FalsePositiveCase {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]FalsePositiveCase, 0, len(s.Cases))
	for _, c := range s.Cases {
		out = append(out, *c)
	}
	return out
}

// AddContext 人工补充上下文。补充上下文只记录，不直接恢复内容。
func (s *Store) AddContext(caseID, author, text string) error {
	if text == "" {
		return errors.New("上下文内容不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.findLocked(caseID)
	if c == nil {
		return fmt.Errorf("工单 %s 不存在", caseID)
	}
	c.Contexts = append(c.Contexts, ContextSupplement{
		Author: author, Text: text, CreatedAt: time.Now(),
	})
	c.UpdatedAt = time.Now()
	return s.saveLocked()
}

// Review 提交复核。复核通过后按分类更新规则或例外：
// 上下文误解 → 新增例外；规则冲突 → 修正规则动作；真实违规 → 仅确认，不改动。
func (s *Store) Review(caseID, reviewer string, cat Category, approved bool, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.findLocked(caseID)
	if c == nil {
		return fmt.Errorf("工单 %s 不存在", caseID)
	}
	c.Reviews = append(c.Reviews, ReviewRecord{
		Reviewer: reviewer, Category: cat, Approved: approved,
		Note: note, CreatedAt: time.Now(),
	})
	c.Category = cat
	c.UpdatedAt = time.Now()
	if !approved {
		return s.saveLocked()
	}
	switch cat {
	case CategoryRealViolation:
		c.Status = StatusConfirmed
	case CategoryContextMisunderstanding:
		c.Status = StatusReviewed
		for _, rid := range c.Sample.HitRules {
			s.Except = append(s.Except, Exception{
				RuleID: rid, ContentID: c.Sample.ContentID,
				Reason: "复核通过：上下文误解，加入例外", CreatedAt: time.Now(),
			})
		}
	case CategoryRuleConflict:
		c.Status = StatusReviewed
		s.resolveConflictLocked(c)
	default:
		return fmt.Errorf("未知分类 %q", cat)
	}
	return s.saveLocked()
}

// resolveConflictLocked 规则冲突复核通过后，把冲突中的 allow 规则收紧为 review。
func (s *Store) resolveConflictLocked(c *FalsePositiveCase) {
	hit := map[string]bool{}
	for _, id := range c.Sample.HitRules {
		hit[id] = true
	}
	for i := range s.Rules {
		if hit[s.Rules[i].ID] && s.Rules[i].Action == "allow" {
			s.Rules[i].Action = "review"
		}
	}
}

// RulesSnapshot 返回当前规则与例外。
func (s *Store) RulesSnapshot() ([]Rule, []Exception) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.Rules), slices.Clone(s.Except)
}

// DefaultRules 内置审核规则，动作含 block / allow，用于规则冲突判定。
func DefaultRules() []Rule {
	return []Rule{
		{ID: "R-101", Name: "暴力内容拦截", Pattern: "杀|砍|血腥", Action: "block", Enabled: true},
		{ID: "R-102", Name: "科普教育放行", Pattern: "辨别|公告|教育", Action: "allow", Enabled: true},
		{ID: "R-201", Name: "医疗建议拦截", Pattern: "药|处方", Action: "block", Enabled: true},
		{ID: "R-301", Name: "诈骗引流拦截", Pattern: "加微信|日赚", Action: "block", Enabled: true},
		{ID: "R-401", Name: "违禁品拦截", Pattern: "代购|避税", Action: "block", Enabled: true},
	}
}

// saveLocked 把工单与规则/例外分别写入 JSON 文件（调用方须持锁）。
func (s *Store) saveLocked() error {
	cases, err := json.MarshalIndent(map[string]any{"cases": s.Cases}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.casesFile(), cases, 0o644); err != nil {
		return err
	}
	rules, err := json.MarshalIndent(map[string]any{
		"rules": s.Rules, "exceptions": s.Except,
	}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.rulesFile(), rules, 0o644)
}
