package service

import (
	"fmt"
	"strings"

	"retirementcalendar/internal/domain"
)

type ModelPatch struct {
	Name           *string                       `json:"name"`
	Provider       *string                       `json:"provider"`
	Family         *string                       `json:"family"`
	RetirementDate *string                       `json:"retirement_date"`
	Status         *string                       `json:"status"`
	Capabilities   *[]string                     `json:"capabilities"`
	Mock           *domain.MockCapabilityProfile `json:"mock"`
	ClearMock      bool                          `json:"clear_mock"`
}

type DependencyPatch struct {
	Kind                 *string   `json:"kind"`
	Name                 *string   `json:"name"`
	Description          *string   `json:"description"`
	ModelID              *string   `json:"model_id"`
	TargetModelID        *string   `json:"target_model_id"`
	RequiredCapabilities *[]string `json:"required_capabilities"`
}

func (s *Service) CreateModel(model domain.Model) (domain.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	model = normalizeModel(model, now)
	if model.ID == "" {
		model.ID = newID("model")
	}
	if err := domain.ValidateModel(model); err != nil {
		return domain.Model{}, err
	}
	var created domain.Model
	err := s.mutate(func(state *domain.State) error {
		for _, existing := range state.Models {
			if existing.ID == model.ID {
				return fmt.Errorf("模型 %q 已存在", model.ID)
			}
		}
		state.Models = append(state.Models, model)
		created = model
		_, err := s.writeSnapshot(state, "model", model.ID, nil, model, map[string]string{"operation": "create"})
		return err
	})
	return created, err
}

func (s *Service) UpdateModel(id string, patch ModelPatch) (domain.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	var updated domain.Model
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
		before := state.Models[index]
		model := before
		if patch.Name != nil {
			model.Name = *patch.Name
		}
		if patch.Provider != nil {
			model.Provider = *patch.Provider
		}
		if patch.Family != nil {
			model.Family = *patch.Family
		}
		if patch.RetirementDate != nil {
			model.RetirementDate = *patch.RetirementDate
		}
		if patch.Status != nil {
			if *patch.Status == domain.ModelRetired && before.Status != domain.ModelRetired {
				return fmt.Errorf("模型 %q 必须通过下线接口退役，以执行迁移验证门禁", before.ID)
			}
			if before.Status == domain.ModelRetired && *patch.Status != domain.ModelRetired {
				return fmt.Errorf("已下线模型不能直接改回 %s", *patch.Status)
			}
			model.Status = *patch.Status
		}
		if patch.Capabilities != nil {
			model.Capabilities = *patch.Capabilities
		}
		if patch.ClearMock {
			model.Mock = nil
		} else if patch.Mock != nil {
			model.Mock = patch.Mock
		}
		model = normalizeModel(model, s.now().UTC())
		model.ID = before.ID
		model.CreatedAt = before.CreatedAt
		if err := domain.ValidateModel(model); err != nil {
			return err
		}
		state.Models[index] = model
		updated = model
		_, err := s.writeSnapshot(state, "model", model.ID, before, model, map[string]string{"operation": "update"})
		return err
	})
	return updated, err
}

func (s *Service) DeleteModel(id string) (domain.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	var removed domain.Model
	err := s.mutate(func(state *domain.State) error {
		for _, dependency := range state.Dependencies {
			if dependency.ModelID == id || dependency.TargetModelID == id {
				return fmt.Errorf("模型 %q 仍被依赖 %q 引用，不能删除", id, dependency.Name)
			}
		}
		for _, batch := range state.Batches {
			if batch.FromModelID == id || batch.ToModelID == id {
				return fmt.Errorf("模型 %q 仍被迁移批次 %q 引用，不能删除", id, batch.Name)
			}
		}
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
		removed = state.Models[index]
		state.Models = append(state.Models[:index], state.Models[index+1:]...)
		_, err := s.writeSnapshot(state, "model", id, removed, nil, map[string]string{"operation": "delete"})
		return err
	})
	return removed, err
}

func (s *Service) CreateDependency(dependency domain.Dependency) (domain.Dependency, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	dependency = normalizeDependency(dependency, now)
	dependency.MigrationState = domain.MigrationUnmigrated
	if dependency.ID == "" {
		dependency.ID = newID("dep")
	}
	var created domain.Dependency
	err := s.mutate(func(state *domain.State) error {
		if _, ok := s.findModel(*state, dependency.ModelID); !ok {
			return fmt.Errorf("当前模型 %q 不存在", dependency.ModelID)
		}
		if _, ok := s.findModel(*state, dependency.TargetModelID); !ok {
			return fmt.Errorf("目标模型 %q 不存在", dependency.TargetModelID)
		}
		for _, existing := range state.Dependencies {
			if existing.ID == dependency.ID {
				return fmt.Errorf("依赖 %q 已存在", dependency.ID)
			}
		}
		if err := domain.ValidateDependency(dependency); err != nil {
			return err
		}
		state.Dependencies = append(state.Dependencies, dependency)
		created = dependency
		_, err := s.writeSnapshot(state, "dependency", dependency.ID, nil, dependency, map[string]string{"operation": "create"})
		return err
	})
	return created, err
}

func (s *Service) UpdateDependency(id string, patch DependencyPatch) (domain.Dependency, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	var updated domain.Dependency
	err := s.mutate(func(state *domain.State) error {
		index := -1
		for i := range state.Dependencies {
			if state.Dependencies[i].ID == id {
				index = i
				break
			}
		}
		if index < 0 {
			return fmt.Errorf("依赖 %q 不存在", id)
		}
		before := state.Dependencies[index]
		dependency := before
		if patch.Kind != nil {
			dependency.Kind = *patch.Kind
		}
		if patch.Name != nil {
			dependency.Name = *patch.Name
		}
		if patch.Description != nil {
			dependency.Description = *patch.Description
		}
		if patch.ModelID != nil {
			dependency.ModelID = *patch.ModelID
		}
		if patch.TargetModelID != nil {
			dependency.TargetModelID = *patch.TargetModelID
		}
		if patch.RequiredCapabilities != nil {
			dependency.RequiredCapabilities = *patch.RequiredCapabilities
		}
		if before.BatchID != "" {
			if patch.ModelID != nil && strings.TrimSpace(*patch.ModelID) != before.ModelID {
				return fmt.Errorf("依赖属于迁移批次，不能直接更换当前模型")
			}
			if patch.TargetModelID != nil && strings.TrimSpace(*patch.TargetModelID) != before.TargetModelID {
				return fmt.Errorf("依赖属于迁移批次，不能直接更换目标模型")
			}
		}
		dependency = normalizeDependency(dependency, s.now().UTC())
		dependency.ID = before.ID
		dependency.CreatedAt = before.CreatedAt
		dependency.BatchID = before.BatchID
		dependency.MigrationState = before.MigrationState
		if _, ok := s.findModel(*state, dependency.ModelID); !ok {
			return fmt.Errorf("当前模型 %q 不存在", dependency.ModelID)
		}
		if _, ok := s.findModel(*state, dependency.TargetModelID); !ok {
			return fmt.Errorf("目标模型 %q 不存在", dependency.TargetModelID)
		}
		if err := domain.ValidateDependency(dependency); err != nil {
			return err
		}
		state.Dependencies[index] = dependency
		updated = dependency
		_, err := s.writeSnapshot(state, "dependency", dependency.ID, before, dependency, map[string]string{"operation": "update"})
		return err
	})
	return updated, err
}

func (s *Service) DeleteDependency(id string) (domain.Dependency, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id = strings.TrimSpace(id)
	var removed domain.Dependency
	err := s.mutate(func(state *domain.State) error {
		for _, batch := range state.Batches {
			for _, dependencyID := range batch.DependencyIDs {
				if dependencyID == id {
					return fmt.Errorf("依赖仍属于迁移批次 %q，请先回滚或验证批次", batch.Name)
				}
			}
		}
		index := -1
		for i := range state.Dependencies {
			if state.Dependencies[i].ID == id {
				index = i
				break
			}
		}
		if index < 0 {
			return fmt.Errorf("依赖 %q 不存在", id)
		}
		removed = state.Dependencies[index]
		state.Dependencies = append(state.Dependencies[:index], state.Dependencies[index+1:]...)
		_, err := s.writeSnapshot(state, "dependency", id, removed, nil, map[string]string{"operation": "delete"})
		return err
	})
	return removed, err
}
