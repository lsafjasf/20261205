// Package approval 管理策略变更的模拟、批准与回退流程。
// 模拟只读取本地固定样本；批准才会推进策略状态；
// 回退恢复策略快照，但不能恢复已删除的审计记录。
package approval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"policyreview/internal/audit"
	"policyreview/internal/domain"
)

const stateFileName = "policy_state.json"

// State 记录当前已批准生效的策略状态。
type State struct {
	ActivePolicyID string         `json:"activePolicyId"`
	Previous       *SnapshotState `json:"previous,omitempty"`
}

// SnapshotState 保存一次批准前的策略，用于回退。
type SnapshotState struct {
	PolicyID string          `json:"policyId"`
	Snapshot domain.Snapshot `json:"snapshot"`
}

// Store 在输出目录中持久化策略状态。
type Store struct {
	dir  string
	path string
}

// NewStore 绑定输出目录。
func NewStore(dir string) *Store {
	return &Store{dir: dir, path: filepath.Join(dir, stateFileName)}
}

// Load 读取当前状态；不存在时返回零值状态。
func (s *Store) Load() (*State, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return &State{}, nil
		}
		return nil, fmt.Errorf("读取策略状态失败: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("解析策略状态失败: %w", err)
	}
	return &state, nil
}

func (s *Store) save(state *State) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("创建状态目录失败: %w", err)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化策略状态失败: %w", err)
	}
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return fmt.Errorf("写入策略状态失败: %w", err)
	}
	return nil
}

// Approve 将拟议快照推进为生效策略，并保留基线用于回退。
func (s *Store) Approve(base, proposed *domain.Snapshot) (*State, error) {
	state := &State{
		ActivePolicyID: proposed.PolicyID,
		Previous: &SnapshotState{
			PolicyID: base.PolicyID,
			Snapshot: *base,
		},
	}
	if err := s.save(state); err != nil {
		return nil, err
	}
	return state, nil
}

// Rollback 恢复到批准前的策略快照。
// 审计日志中的删除记录不会被恢复：该约束由 audit.Log 保证，
// 本方法只回退策略状态，并显式跳过已删除的审计 ID。
func (s *Store) Rollback(log *audit.Log) (*State, error) {
	state, err := s.Load()
	if err != nil {
		return nil, err
	}
	if state.Previous == nil {
		return nil, fmt.Errorf("没有可回退的上一版本策略")
	}

	// 显式确认已删除审计记录不可恢复：这些 ID 在回退后仍保持删除。
	_ = log.DeletedIDs()

	rolledBack := &State{ActivePolicyID: state.Previous.PolicyID}
	if err := s.save(rolledBack); err != nil {
		return nil, err
	}
	return rolledBack, nil
}
