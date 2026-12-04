// Package service 编排实验分流：稳定哈希分桶、用户属性快照、
// 冲突优先级裁决以及实验停止后的历史归属保留。
package service

import (
	"fmt"
	"sort"
	"time"

	"experiment-split/internal/experiment"
	stablehash "experiment-split/internal/hash"
	"experiment-split/internal/priority"
	"experiment-split/internal/store"
)

// Store 是服务依赖的持久化能力集合。
type Store interface {
	ListExperiments() []*experiment.Experiment
	GetExperiment(id string) (*experiment.Experiment, error)
	UpsertExperiment(exp *experiment.Experiment) error
	Assignments(userID string) []experiment.Assignment
	AllAssignments() map[string][]experiment.Assignment
	SaveAssignments(userID string, items []experiment.Assignment) error
	UserSnapshot(userID string) (experiment.UserSnapshot, error)
	SaveUserSnapshot(snapshot experiment.UserSnapshot) error
}

// Service 是实验分流应用服务。
type Service struct {
	store    Store
	resolver priority.Resolver
	now      func() time.Time
}

func New(st Store, resolver priority.Resolver) *Service {
	return &Service{store: st, resolver: resolver, now: time.Now}
}

// WithClock 替换时钟，仅供测试使用。
func (s *Service) WithClock(clock func() time.Time) *Service {
	s.now = clock
	return s
}

// Evaluate 为用户执行一次完整分流评估：
//  1. 更新用户属性快照（属性不参与哈希，不影响既有归属）；
//  2. 按冲突域分组运行中实验，冲突实验交由优先级解析器裁决；
//  3. 已有归属保持粘性，仅对新归属执行稳定哈希；
//  4. 已停止实验的历史归属原样保留并标记 retained。
func (s *Service) Evaluate(userID string, attrs map[string]any) (experiment.EvaluateResult, error) {
	if userID == "" {
		return experiment.EvaluateResult{}, fmt.Errorf("userID must not be empty")
	}
	snapshot := experiment.UserSnapshot{UserID: userID, Attrs: attrs, UpdatedAt: s.now()}
	if err := s.store.SaveUserSnapshot(snapshot); err != nil {
		return experiment.EvaluateResult{}, fmt.Errorf("save user snapshot: %w", err)
	}

	existing := indexAssignments(s.store.Assignments(userID))
	all := s.store.ListExperiments()
	byID := map[string]*experiment.Experiment{}
	domains := map[string][]*experiment.Experiment{}
	for _, exp := range all {
		byID[exp.ID] = exp
		domains[exp.ConflictDomain] = append(domains[exp.ConflictDomain], exp)
	}

	result := experiment.EvaluateResult{UserID: userID}
	next := map[string]experiment.Assignment{}
	handled := map[string]bool{}

	for domain, members := range domains {
		running := make([]*experiment.Experiment, 0, len(members))
		for _, exp := range members {
			if exp.Status == experiment.StatusRunning {
				running = append(running, exp)
			}
		}
		if len(running) == 0 {
			// 整个冲突域的实验均已停止：保留全部历史归属。
			for _, exp := range members {
				handled[exp.ID] = true
				if prior, ok := existing[exp.ID]; ok {
					prior.Active = false
					prior.Retained = true
					next[exp.ID] = prior
				}
			}
			continue
		}

		winner, losers, rule, reason := s.resolver.Resolve(domain, running)
		if len(running) > 1 {
			loserIDs := make([]string, 0, len(losers))
			for _, loser := range losers {
				loserIDs = append(loserIDs, loser.ID)
			}
			result.Conflicts = append(result.Conflicts, experiment.ConflictNotice{
				Domain:   domain,
				WinnerID: winner.ID,
				LoserIDs: loserIDs,
				Rule:     rule,
				Reason:   reason,
			})
		}

		for _, exp := range members {
			handled[exp.ID] = true
			prior, hadPrior := existing[exp.ID]
			switch {
			case exp.ID == winner.ID && hadPrior:
				prior.Active = true
				next[exp.ID] = prior
			case exp.ID == winner.ID:
				assignment, err := s.assign(exp, userID)
				if err != nil {
					return experiment.EvaluateResult{}, err
				}
				next[exp.ID] = assignment
			case hadPrior:
				// 冲突裁决的败者或已停止实验：历史记录保留但不再活跃。
				prior.Active = false
				if exp.Status == experiment.StatusStopped {
					prior.Retained = true
				} else {
					prior.Reassigned = true
				}
				next[exp.ID] = prior
			}
		}
	}

	// 防御性兜底：实验定义已被删除时，归属记录仍然保留。
	for expID, retained := range existing {
		if !handled[expID] {
			next[expID] = retained
		}
	}

	result.Assignments = flatten(next)
	if err := s.store.SaveAssignments(userID, result.Assignments); err != nil {
		return experiment.EvaluateResult{}, fmt.Errorf("save assignments: %w", err)
	}
	return result, nil
}

func (s *Service) assign(exp *experiment.Experiment, userID string) (experiment.Assignment, error) {
	salt := "exp:" + exp.ID + ":v1"
	bucket, basis, err := stablehash.Bucket(salt, userID)
	if err != nil {
		return experiment.Assignment{}, err
	}
	groupName, err := stablehash.PickGroup(exp.Groups, bucket)
	if err != nil {
		return experiment.Assignment{}, fmt.Errorf("experiment %q pick group: %w", exp.ID, err)
	}
	return experiment.Assignment{
		ExperimentID: exp.ID,
		GroupName:    groupName,
		Bucket:       bucket,
		Basis:        basis,
		AssignedAt:   s.now(),
		Active:       true,
	}, nil
}

// StopExperiment 停止实验：状态落盘，已有用户归属保留为历史记录，
// 不删除任何分流结果；后续评估不再向新用户分配该实验。
func (s *Service) StopExperiment(id string) (*experiment.Experiment, error) {
	exp, err := s.store.GetExperiment(id)
	if err != nil {
		return nil, err
	}
	if exp.Status == experiment.StatusStopped {
		return exp, nil
	}
	exp.Status = experiment.StatusStopped
	stoppedAt := s.now()
	exp.StoppedAt = &stoppedAt
	if err := s.store.UpsertExperiment(exp); err != nil {
		return nil, fmt.Errorf("persist stopped experiment: %w", err)
	}

	for userID, items := range s.store.AllAssignments() {
		changed := false
		for i := range items {
			if items[i].ExperimentID == id && items[i].Active {
				items[i].Active = false
				items[i].Retained = true
				changed = true
			}
		}
		if changed {
			if err := s.store.SaveAssignments(userID, items); err != nil {
				return nil, fmt.Errorf("retain assignments for user %q: %w", userID, err)
			}
		}
	}
	return exp, nil
}

// ActiveConflicts 返回当前运行中实验的冲突清单，供实验页展示提示。
func (s *Service) ActiveConflicts() []experiment.ConflictNotice {
	domains := map[string][]*experiment.Experiment{}
	for _, exp := range s.store.ListExperiments() {
		if exp.Status == experiment.StatusRunning {
			domains[exp.ConflictDomain] = append(domains[exp.ConflictDomain], exp)
		}
	}
	notices := make([]experiment.ConflictNotice, 0)
	for domain, candidates := range domains {
		if len(candidates) <= 1 {
			continue
		}
		winner, losers, rule, reason := s.resolver.Resolve(domain, candidates)
		loserIDs := make([]string, 0, len(losers))
		for _, loser := range losers {
			loserIDs = append(loserIDs, loser.ID)
		}
		notices = append(notices, experiment.ConflictNotice{
			Domain:   domain,
			WinnerID: winner.ID,
			LoserIDs: loserIDs,
			Rule:     rule,
			Reason:   reason,
		})
	}
	return notices
}

func indexAssignments(items []experiment.Assignment) map[string]experiment.Assignment {
	out := map[string]experiment.Assignment{}
	for _, item := range items {
		out[item.ExperimentID] = item
	}
	return out
}

func flatten(indexed map[string]experiment.Assignment) []experiment.Assignment {
	out := make([]experiment.Assignment, 0, len(indexed))
	for _, item := range indexed {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ExperimentID < out[j].ExperimentID
	})
	return out
}

// 确保 *store.JSONStore 满足服务的存储接口。
var _ Store = (*store.JSONStore)(nil)
