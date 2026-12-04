package engine

import (
	"fmt"
	"time"

	"entitlementsim/internal/domain"
	"entitlementsim/internal/store"
)

type TaskService struct {
	Store   *store.Store
	Catalog domain.Catalog
	Now     Clock
}

func NewTaskService(st *store.Store, catalog domain.Catalog, now Clock) *TaskService {
	if now == nil {
		now = time.Now
	}
	return &TaskService{Store: st, Catalog: catalog, Now: now}
}

func (s *TaskService) StartTask(accountID, modelID string) (domain.Task, domain.Snapshot, error) {
	now := s.Now()
	account, err := s.Store.LoadAccount(accountID)
	if err != nil {
		return domain.Task{}, domain.Snapshot{}, fmt.Errorf("加载账户失败: %w", err)
	}
	if account.Status != domain.AccountActive {
		return domain.Task{}, domain.Snapshot{}, fmt.Errorf("账户未处于激活状态，无法启动任务")
	}
	effective := account.EffectiveEntitlements(now)
	if !contains(effective.Models, modelID) {
		return domain.Task{}, domain.Snapshot{}, fmt.Errorf("当前有效权益不包含模型 %s", modelID)
	}
	model, err := s.Catalog.Model(modelID)
	if err != nil {
		return domain.Task{}, domain.Snapshot{}, err
	}
	snapshotTools := []string{}
	for _, toolID := range effective.Tools {
		if contains(model.SupportedTools, toolID) {
			snapshotTools = append(snapshotTools, toolID)
		}
	}
	task := domain.Task{
		ID:        store.NewID("task"),
		AccountID: accountID,
		ModelID:   modelID,
		Status:    domain.TaskRunning,
		StartedAt: now,
	}
	snapshot := domain.Snapshot{
		ID:           store.NewID("snap"),
		TaskID:       task.ID,
		AccountID:    accountID,
		PlanID:       account.PlanID,
		ModelID:      modelID,
		Tools:        snapshotTools,
		CapturedAt:   now,
		Entitlements: domain.CloneEntitlements(effective),
	}
	task.SnapshotID = snapshot.ID
	if err := s.Store.SaveSnapshot(snapshot); err != nil {
		return domain.Task{}, domain.Snapshot{}, err
	}
	if err := s.Store.SaveTask(task); err != nil {
		return domain.Task{}, domain.Snapshot{}, err
	}
	return task, snapshot, nil
}

func (s *TaskService) CompleteTask(taskID string) (domain.Task, error) {
	now := s.Now()
	task, err := s.Store.LoadTask(taskID)
	if err != nil {
		return domain.Task{}, err
	}
	if task.Status != domain.TaskRunning {
		return domain.Task{}, fmt.Errorf("任务 %s 不在运行中", taskID)
	}
	task.Status = domain.TaskCompleted
	task.CompletedAt = &now
	if err := s.Store.SaveTask(task); err != nil {
		return domain.Task{}, err
	}
	return task, nil
}
