package engine

import (
	"fmt"
	"time"

	"entitlementsim/internal/domain"
)

const (
	impactUnchanged = "unchanged"
	impactHardened  = "hardened"
)

func (e *Engine) attachTaskImpacts(req Request, now time.Time, result *domain.SimulationResult) error {
	tasks, err := e.Store.ListTasksByAccount(req.AccountID)
	if err != nil {
		return fmt.Errorf("加载任务列表失败: %w", err)
	}
	for _, task := range tasks {
		if task.Status != domain.TaskRunning {
			continue
		}
		snapshots, err := e.Store.LoadSnapshotsByTask(task.ID)
		if err != nil {
			return fmt.Errorf("加载任务快照失败: %w", err)
		}
		if len(snapshots) == 0 {
			return fmt.Errorf("运行中任务 %s 缺少启动快照", task.ID)
		}
		snapshot := snapshots[0]
		impact := domain.TaskImpact{
			TaskID:     task.ID,
			ModelID:    task.ModelID,
			SnapshotID: snapshot.ID,
			Snapshot:   snapshot,
			Impact:     impactUnchanged,
			Message:    "按启动快照继续运行，套餐变更不影响本任务已锁定的模型、上下文、工具与并发额度",
		}
		if req.Operation == domain.OpDowngrade || req.Operation == domain.OpDeactivate {
			impact.Impact = impactHardened
			if req.Operation == domain.OpDeactivate {
				impact.Message = "账户停用后仍按启动快照跑完本任务；任务结束前新请求将被拒绝，不再允许新建任务"
			} else {
				impact.Message = "降级不打断本任务：按启动快照保留当前模型与工具运行至完成，新任务按降级后的权益执行"
			}
			if !contains(result.Projected.Models, task.ModelID) {
				impact.Message += fmt.Sprintf("；模型 %s 在新权益中已不可用于新任务", task.ModelID)
			}
		}
		if req.Operation == domain.OpUpgrade {
			impact.Message = "升级不改变已启动任务的运行快照；如需更高上下文或新模型，请在变更生效后新建任务"
		}
		if req.Operation == domain.OpTempAuth {
			impact.Message = "临时授权不影响已启动任务；授权生效期间新建任务可使用临时增加的模型、工具与额度"
		}
		result.TaskImpacts = append(result.TaskImpacts, impact)
	}
	return nil
}
