package service

import (
	"context"
	"fmt"
	"strings"

	"retirementcalendar/internal/domain"
)

type BatchInput struct {
	Name          string   `json:"name"`
	FromModelID   string   `json:"from_model_id"`
	ToModelID     string   `json:"to_model_id"`
	DependencyIDs []string `json:"dependency_ids"`
}

func (s *Service) CreateBatch(input BatchInput) (domain.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	input.Name = strings.TrimSpace(input.Name)
	input.FromModelID = strings.TrimSpace(input.FromModelID)
	input.ToModelID = strings.TrimSpace(input.ToModelID)
	if input.Name == "" {
		input.Name = fmt.Sprintf("迁移批次 %s → %s", input.FromModelID, input.ToModelID)
	}
	if input.FromModelID == input.ToModelID {
		return domain.Batch{}, fmt.Errorf("起止模型不能相同")
	}
	var created domain.Batch
	err := s.mutate(func(state *domain.State) error {
		if _, ok := s.findModel(*state, input.FromModelID); !ok {
			return fmt.Errorf("起始模型 %q 不存在", input.FromModelID)
		}
		toModel, ok := s.findModel(*state, input.ToModelID)
		if !ok {
			return fmt.Errorf("目标模型 %q 不存在", input.ToModelID)
		}
		if toModel.Status == domain.ModelRetired {
			return fmt.Errorf("目标模型 %q 已下线，不能接收迁移", input.ToModelID)
		}
		dependencies, err := s.selectBatchDependencies(state, input)
		if err != nil {
			return err
		}
		batch := domain.Batch{
			ID:            newID("batch"),
			Name:          input.Name,
			FromModelID:   input.FromModelID,
			ToModelID:     input.ToModelID,
			State:         domain.BatchDraft,
			DependencyIDs: input.DependencyIDs,
			Baseline:      makeBaseline(dependencies),
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		state.Batches = append(state.Batches, batch)
		created = batch
		_, snapErr := s.writeSnapshot(state, "migration_batch", batch.ID, dependencies, batch, map[string]string{
			"operation":  "create",
			"from_model": input.FromModelID,
			"to_model":   input.ToModelID,
		})
		return snapErr
	})
	return created, err
}

func (s *Service) selectBatchDependencies(state *domain.State, input BatchInput) ([]domain.Dependency, error) {
	if len(input.DependencyIDs) == 0 {
		return nil, fmt.Errorf("至少选择一个依赖")
	}
	seen := make(map[string]struct{}, len(input.DependencyIDs))
	dependencies := make([]domain.Dependency, 0, len(input.DependencyIDs))
	for _, id := range input.DependencyIDs {
		if _, ok := seen[id]; ok {
			return nil, fmt.Errorf("依赖 %q 重复", id)
		}
		seen[id] = struct{}{}
		dependency, ok := s.findDependency(*state, id)
		if !ok {
			return nil, fmt.Errorf("依赖 %q 不存在", id)
		}
		if dependency.ModelID != input.FromModelID {
			return nil, fmt.Errorf("依赖 %q 当前模型不是 %q", dependency.Name, input.FromModelID)
		}
		if dependency.TargetModelID != input.ToModelID {
			return nil, fmt.Errorf("依赖 %q 的目标模型不是 %q", dependency.Name, input.ToModelID)
		}
		if dependency.MigrationState == domain.MigrationMigrated {
			return nil, fmt.Errorf("依赖 %q 已迁移，不能加入新批次", dependency.Name)
		}
		if dependency.BatchID != "" {
			return nil, fmt.Errorf("依赖 %q 已属于批次 %q", dependency.Name, dependency.BatchID)
		}
		dependencies = append(dependencies, dependency)
	}
	return dependencies, nil
}

func makeBaseline(dependencies []domain.Dependency) []domain.DependencyBaseline {
	baseline := make([]domain.DependencyBaseline, 0, len(dependencies))
	for _, dependency := range dependencies {
		baseline = append(baseline, domain.DependencyBaseline{
			DependencyID:   dependency.ID,
			ModelID:        dependency.ModelID,
			MigrationState: dependency.MigrationState,
			BatchID:        dependency.BatchID,
		})
	}
	return baseline
}

func (s *Service) StartBatch(ctx context.Context, id string) (domain.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	var result domain.Batch
	err := s.mutate(func(state *domain.State) error {
		index, batch, err := s.batchIndex(*state, id)
		if err != nil {
			return err
		}
		if batch.State != domain.BatchDraft && batch.State != domain.BatchPaused && batch.State != domain.BatchRolledBack {
			return fmt.Errorf("批次当前状态 %s 不能启动", batch.State)
		}
		for _, dependencyID := range batch.DependencyIDs {
			dependency, ok := s.findDependency(*state, dependencyID)
			if !ok {
				return fmt.Errorf("批次依赖 %q 不存在", dependencyID)
			}
			if dependency.BatchID != "" && dependency.BatchID != batch.ID {
				return fmt.Errorf("依赖 %q 已属于其他批次 %q，不能重复迁移", dependency.Name, dependency.BatchID)
			}
			if dependency.MigrationState == domain.MigrationMigrated && dependency.BatchID != batch.ID {
				return fmt.Errorf("依赖 %q 已由其他批次迁移", dependency.Name)
			}
		}
		if err := s.ensureBatchCompatible(ctx, *state, batch); err != nil {
			return err
		}
		before := cloneState(*state)
		now := s.now().UTC()
		updated := batch
		updated.State = domain.BatchRunning
		updated.UpdatedAt = now
		updated.StartedAt = &now
		updated.PausedAt = nil
		updated.RolledBackAt = nil
		updated.VerifiedAt = nil
		updatedDependencies, err := s.migrateDependencies(state, updated)
		if err != nil {
			return err
		}
		state.Batches[index] = updated
		result = updated
		_, snapErr := s.writeSnapshot(state, "migration_batch", id, before, map[string]any{
			"batch":        updated,
			"dependencies": updatedDependencies,
		}, map[string]string{"operation": "start"})
		return snapErr
	})
	return result, err
}

func (s *Service) ResumeBatch(ctx context.Context, id string) (domain.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	var result domain.Batch
	err := s.mutate(func(state *domain.State) error {
		index, batch, err := s.batchIndex(*state, id)
		if err != nil {
			return err
		}
		if batch.State != domain.BatchPaused {
			return fmt.Errorf("批次当前状态 %s 不能继续", batch.State)
		}
		if err := s.ensureBatchCompatible(ctx, *state, batch); err != nil {
			return err
		}
		before := cloneState(*state)
		now := s.now().UTC()
		batch.State = domain.BatchRunning
		batch.UpdatedAt = now
		batch.PausedAt = nil
		state.Batches[index] = batch
		result = batch
		_, snapErr := s.writeSnapshot(state, "migration_batch", id, before, map[string]any{
			"batch": batch,
		}, map[string]string{"operation": "resume"})
		return snapErr
	})
	return result, err
}

func (s *Service) PauseBatch(id string) (domain.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeBatchState(id, "pause", domain.BatchRunning, domain.BatchPaused)
}

func (s *Service) changeBatchState(id, operation, from, to string) (domain.Batch, error) {
	id = strings.TrimSpace(id)
	var result domain.Batch
	err := s.mutate(func(state *domain.State) error {
		index, batch, err := s.batchIndex(*state, id)
		if err != nil {
			return err
		}
		if batch.State != from {
			return fmt.Errorf("批次当前状态 %s 不能执行 %s", batch.State, operation)
		}
		before := cloneState(*state)
		now := s.now().UTC()
		batch.State = to
		batch.UpdatedAt = now
		if to == domain.BatchPaused {
			batch.PausedAt = &now
		}
		state.Batches[index] = batch
		result = batch
		_, snapErr := s.writeSnapshot(state, "migration_batch", id, before, map[string]any{
			"batch": batch,
		}, map[string]string{"operation": operation})
		return snapErr
	})
	return result, err
}

func (s *Service) RollbackBatch(id string) (domain.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	var result domain.Batch
	err := s.mutate(func(state *domain.State) error {
		index, batch, err := s.batchIndex(*state, id)
		if err != nil {
			return err
		}
		switch batch.State {
		case domain.BatchRunning, domain.BatchPaused, domain.BatchVerified:
		default:
			return fmt.Errorf("批次当前状态 %s 不能回滚", batch.State)
		}
		before := cloneState(*state)
		if err := s.restoreBaseline(state, batch); err != nil {
			return err
		}
		now := s.now().UTC()
		batch.State = domain.BatchRolledBack
		batch.UpdatedAt = now
		batch.RolledBackAt = &now
		batch.VerifiedAt = nil
		batch.PausedAt = nil
		state.Batches[index] = batch
		result = batch
		_, snapErr := s.writeSnapshot(state, "migration_batch", id, before, map[string]any{
			"batch":               batch,
			"restored_old_values": batch.Baseline,
		}, map[string]string{"operation": "rollback"})
		return snapErr
	})
	return result, err
}

func (s *Service) VerifyBatch(ctx context.Context, id string) (domain.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	var result domain.Batch
	err := s.mutate(func(state *domain.State) error {
		index, batch, err := s.batchIndex(*state, id)
		if err != nil {
			return err
		}
		if batch.State != domain.BatchRunning && batch.State != domain.BatchPaused {
			return fmt.Errorf("批次当前状态 %s 不能验证", batch.State)
		}
		for _, dependencyID := range batch.DependencyIDs {
			dependency, ok := s.findDependency(*state, dependencyID)
			if !ok {
				return fmt.Errorf("批次依赖 %q 不存在", dependencyID)
			}
			if dependency.MigrationState != domain.MigrationMigrated || dependency.ModelID != batch.ToModelID || dependency.BatchID != batch.ID {
				return fmt.Errorf("依赖 %q 尚未迁移到目标模型", dependency.Name)
			}
		}
		if err := s.ensureBatchCompatible(ctx, *state, batch); err != nil {
			return fmt.Errorf("下线前验证失败: %w", err)
		}
		before := cloneState(*state)
		now := s.now().UTC()
		batch.State = domain.BatchVerified
		batch.UpdatedAt = now
		batch.VerifiedAt = &now
		state.Batches[index] = batch
		result = batch
		_, snapErr := s.writeSnapshot(state, "migration_batch", id, before, map[string]any{
			"batch": batch,
		}, map[string]string{"operation": "verify"})
		return snapErr
	})
	return result, err
}

func (s *Service) migrateDependencies(state *domain.State, batch domain.Batch) ([]domain.Dependency, error) {
	now := s.now().UTC()
	migrated := make([]domain.Dependency, 0, len(batch.DependencyIDs))
	for _, dependencyID := range batch.DependencyIDs {
		index := -1
		for i := range state.Dependencies {
			if state.Dependencies[i].ID == dependencyID {
				index = i
				break
			}
		}
		if index < 0 {
			return nil, fmt.Errorf("批次依赖 %q 不存在", dependencyID)
		}
		dependency := state.Dependencies[index]
		dependency.ModelID = batch.ToModelID
		dependency.MigrationState = domain.MigrationMigrated
		dependency.BatchID = batch.ID
		dependency.UpdatedAt = now
		state.Dependencies[index] = dependency
		migrated = append(migrated, dependency)
	}
	return migrated, nil
}

func (s *Service) restoreBaseline(state *domain.State, batch domain.Batch) error {
	now := s.now().UTC()
	for _, baseline := range batch.Baseline {
		index := -1
		for i := range state.Dependencies {
			if state.Dependencies[i].ID == baseline.DependencyID {
				index = i
				break
			}
		}
		if index < 0 {
			return fmt.Errorf("回滚基线依赖 %q 不存在", baseline.DependencyID)
		}
		dependency := state.Dependencies[index]
		dependency.ModelID = baseline.ModelID
		dependency.MigrationState = baseline.MigrationState
		dependency.BatchID = baseline.BatchID
		dependency.UpdatedAt = now
		state.Dependencies[index] = dependency
	}
	return nil
}

func (s *Service) ensureBatchCompatible(ctx context.Context, state domain.State, batch domain.Batch) error {
	_, targetFound := s.findModel(state, batch.ToModelID)
	if !targetFound {
		return fmt.Errorf("目标模型 %q 不在日历中，无法验证能力", batch.ToModelID)
	}
	var failures []string
	probeCache := make(map[string]gapProbeResult)
	for _, dependencyID := range batch.DependencyIDs {
		dependency, ok := s.findDependency(state, dependencyID)
		if !ok {
			failures = append(failures, fmt.Sprintf("%s：依赖不存在", dependencyID))
			continue
		}
		entry, cached := probeCache[dependency.TargetModelID]
		if !cached {
			entry.result, entry.err = s.probe(ctx, dependency.TargetModelID)
			probeCache[dependency.TargetModelID] = entry
		}
		compatibility := domain.AssessCompatibility(
			dependency.TargetModelID,
			dependency.RequiredCapabilities,
			entry.result,
			entry.err,
		)
		if compatibility.State != domain.CompatibilityCompatible {
			detail := strings.Join(compatibility.Reasons, "；")
			if detail == "" {
				detail = compatibility.State
			}
			failures = append(failures, fmt.Sprintf("%s：%s", dependency.Name, detail))
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("迁移前置能力校验未通过（未知能力不等于兼容）：%s", strings.Join(failures, " | "))
	}
	return nil
}

func (s *Service) batchIndex(state domain.State, id string) (int, domain.Batch, error) {
	for i := range state.Batches {
		if state.Batches[i].ID == id {
			return i, state.Batches[i], nil
		}
	}
	return -1, domain.Batch{}, fmt.Errorf("迁移批次 %q 不存在", id)
}
