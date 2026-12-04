package service

import (
	"context"
	"fmt"
	"strings"

	"retirementcalendar/internal/domain"
)

type RouteDecision struct {
	DependencyID   string `json:"dependency_id"`
	RequestID      string `json:"request_id,omitempty"`
	ServingModelID string `json:"serving_model_id"`
	TargetModelID  string `json:"target_model_id"`
	MigrationState string `json:"migration_state"`
	BatchID        string `json:"batch_id,omitempty"`
	BatchState     string `json:"batch_state,omitempty"`
	Migrated       bool   `json:"migrated"`
	SafeFallback   bool   `json:"safe_fallback"`
	Reason         string `json:"reason"`
}

func (s *Service) DecommissionModel(ctx context.Context, id string) (domain.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	var retired domain.Model
	err := s.mutate(func(state *domain.State) error {
		index := -1
		for i := range state.Models {
			if state.Models[i].ID == id {
				index = i
				break
			}
		}
		if index < 0 {
			return fmt.Errorf("模型 %q 不存在", id)
		}
		model := state.Models[index]
		if model.Status == domain.ModelRetired {
			model.UpdatedAt = s.now().UTC()
			state.Models[index] = model
			retired = model
			return nil
		}
		var stillServed []string
		for _, dependency := range state.Dependencies {
			if dependency.ModelID == id {
				stillServed = append(stillServed, fmt.Sprintf("%s(%s)", dependency.Name, dependency.MigrationState))
			}
		}
		if len(stillServed) > 0 {
			return fmt.Errorf("旧模型仍服务未迁移依赖，不能下线: %s", strings.Join(stillServed, "、"))
		}
		var unverified []string
		batchesByID := make(map[string]domain.Batch)
		for _, batch := range state.Batches {
			batchesByID[batch.ID] = batch
		}
		for _, dependency := range state.Dependencies {
			if dependency.MigrationState != domain.MigrationMigrated {
				continue
			}
			batch, found := batchesByID[dependency.BatchID]
			if !found || batch.FromModelID != id {
				continue
			}
			if batch.State != domain.BatchVerified {
				unverified = append(unverified, fmt.Sprintf("%s(%s)", dependency.Name, batch.State))
				continue
			}
			if err := s.ensureBatchCompatible(ctx, *state, batch); err != nil {
				return fmt.Errorf("下线前能力复验失败，批次 %q: %w", batch.Name, err)
			}
			delete(batchesByID, batch.ID)
		}
		if len(unverified) > 0 {
			return fmt.Errorf("仍有迁移未验证，不能下线旧模型: %s", strings.Join(unverified, "、"))
		}
		before := cloneState(*state)
		model.Status = domain.ModelRetired
		model.UpdatedAt = s.now().UTC()
		state.Models[index] = model
		retired = model
		_, snapErr := s.writeSnapshot(state, "model_decommission", id, before, model, map[string]string{
			"operation": "decommission",
		})
		return snapErr
	})
	return retired, err
}

func (s *Service) ResolveRoute(dependencyID, requestID string) (RouteDecision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dependencyID = strings.TrimSpace(dependencyID)
	dependency, ok := s.findDependency(s.state, dependencyID)
	if !ok {
		return RouteDecision{}, fmt.Errorf("依赖 %q 不存在", dependencyID)
	}
	decision := RouteDecision{
		DependencyID:   dependency.ID,
		RequestID:      strings.TrimSpace(requestID),
		ServingModelID: dependency.ModelID,
		TargetModelID:  dependency.TargetModelID,
		MigrationState: dependency.MigrationState,
		BatchID:        dependency.BatchID,
		Migrated:       false,
		Reason:         "依赖未迁移，由旧模型服务",
	}
	if dependency.MigrationState != domain.MigrationMigrated {
		return decision, nil
	}
	batch, found := s.findBatch(s.state, dependency.BatchID)
	if found {
		decision.BatchState = batch.State
	}
	switch {
	case found && batch.State == domain.BatchRunning:
		decision.ServingModelID = dependency.TargetModelID
		decision.Migrated = true
		decision.Reason = "批次运行中，已迁移请求由目标模型服务"
	case found && batch.State == domain.BatchPaused:
		decision.ServingModelID = dependency.TargetModelID
		decision.Migrated = true
		decision.Reason = "批次已暂停，但该依赖已完成迁移"
	case found && batch.State == domain.BatchVerified:
		decision.ServingModelID = dependency.TargetModelID
		decision.Migrated = true
		decision.Reason = "迁移已验证，已迁移请求由目标模型服务"
	default:
		decision.SafeFallback = true
		decision.Reason = "迁移状态或批次不完整，安全降级到旧模型"
	}
	return decision, nil
}
