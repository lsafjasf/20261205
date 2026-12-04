// Package priority 提供冲突实验的优先级裁决。
//
// 当前实现为本地 mock：不依赖任何远程服务，裁决规则与覆盖配置全部
// 在进程内完成，并记录每次裁决的依据，便于实验页展示冲突提示。
package priority

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"experiment-split/internal/experiment"
)

const (
	RuleMockOverride = "mock_override"
	RulePriority     = "priority_desc"
	RuleIDTiebreak   = "id_lexicographic_tiebreak"
)

// Decision 是一次 mock 裁决的留痕。
type Decision struct {
	Domain     string    `json:"domain"`
	WinnerID   string    `json:"winner_id"`
	LoserIDs   []string  `json:"loser_ids"`
	Rule       string    `json:"rule"`
	Reason     string    `json:"reason"`
	ResolvedAt time.Time `json:"resolved_at"`
}

// Resolver 裁决同一冲突域内相互冲突的实验。
type Resolver interface {
	Resolve(domain string, candidates []*experiment.Experiment) (winner *experiment.Experiment, losers []*experiment.Experiment, rule, reason string)
}

// MockResolver 是本地 mock 裁决器。
//
// 优先规则（从高到低）：
//  1. Overrides 中为该冲突域显式指定的实验 ID（mock 覆盖）；
//  2. Priority 数值更大的实验；
//  3. 优先级仍相同则按实验 ID 字典序，保证结果确定可复现。
type MockResolver struct {
	mu        sync.Mutex
	overrides map[string]string
	decisions []Decision
	now       func() time.Time
}

func NewMockResolver(overrides map[string]string) *MockResolver {
	copied := make(map[string]string, len(overrides))
	for domain, id := range overrides {
		copied[domain] = id
	}
	return &MockResolver{
		overrides: copied,
		now:       time.Now,
	}
}

func (r *MockResolver) Resolve(domain string, candidates []*experiment.Experiment) (*experiment.Experiment, []*experiment.Experiment, string, string) {
	if len(candidates) == 0 {
		return nil, nil, "", "no candidate experiments"
	}
	sorted := make([]*experiment.Experiment, len(candidates))
	copy(sorted, candidates)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Priority != sorted[j].Priority {
			return sorted[i].Priority > sorted[j].Priority
		}
		return sorted[i].ID < sorted[j].ID
	})

	rule := RulePriority
	reason := fmt.Sprintf("highest priority=%d", sorted[0].Priority)
	winner := sorted[0]

	if len(sorted) > 1 && sorted[0].Priority == sorted[1].Priority {
		rule = RuleIDTiebreak
		reason = fmt.Sprintf("equal priority=%d, lexicographically smallest id wins", winner.Priority)
	}

	if overrideID, ok := r.overrides[domain]; ok {
		for _, candidate := range sorted {
			if candidate.ID == overrideID {
				winner = candidate
				rule = RuleMockOverride
				reason = fmt.Sprintf("mock override for domain %q pins experiment %q", domain, overrideID)
				break
			}
		}
	}

	losers := make([]*experiment.Experiment, 0, len(sorted)-1)
	loserIDs := make([]string, 0, len(sorted)-1)
	for _, candidate := range sorted {
		if candidate.ID != winner.ID {
			losers = append(losers, candidate)
			loserIDs = append(loserIDs, candidate.ID)
		}
	}

	r.mu.Lock()
	r.decisions = append(r.decisions, Decision{
		Domain:     domain,
		WinnerID:   winner.ID,
		LoserIDs:   loserIDs,
		Rule:       rule,
		Reason:     reason,
		ResolvedAt: r.now(),
	})
	r.mu.Unlock()

	return winner, losers, rule, reason
}

// Decisions 返回 mock 裁决留痕的副本。
func (r *MockResolver) Decisions() []Decision {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Decision, len(r.decisions))
	copy(out, r.decisions)
	return out
}
