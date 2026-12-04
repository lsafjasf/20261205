package flow

import (
	"context"
	"os"
	"strconv"

	"tenantdeactivate/internal/purge"
	"tenantdeactivate/internal/segjob"
	"tenantdeactivate/internal/state"
)

// runRevokeModels 撤销租户在本地 mock 中的全部模型授权。
// 已撤销的授权在恢复时自动跳过，保证幂等。
func (o *Orchestrator) runRevokeModels(ctx context.Context) (int, string, error) {
	tenantID := o.cfg.TenantID
	perms, err := o.cfg.Mock.ListModelPermissions(ctx, tenantID)
	if err != nil {
		return 0, "", err
	}
	revoked, already := 0, 0
	for _, perm := range perms {
		if perm.Status != "granted" {
			already++
			continue
		}
		if _, err := o.cfg.Mock.RevokeModelPermission(ctx, perm.ID); err != nil {
			return revoked, "", err
		}
		revoked++
		o.logf("  撤销模型权限 %s（模型 %s）", perm.ID, perm.Model)
	}
	summary := formatSummary("撤销模型权限", "项", revoked, len(perms), already)
	return revoked, summary, nil
}

// runDisableKeys 停用租户在本地 mock 中的全部 API Key。
func (o *Orchestrator) runDisableKeys(ctx context.Context) (int, string, error) {
	tenantID := o.cfg.TenantID
	keys, err := o.cfg.Mock.ListAPIKeys(ctx, tenantID)
	if err != nil {
		return 0, "", err
	}
	disabled, already := 0, 0
	for _, key := range keys {
		if key.Status != "active" {
			already++
			continue
		}
		if _, err := o.cfg.Mock.DisableAPIKey(ctx, key.ID); err != nil {
			return disabled, "", err
		}
		disabled++
		o.logf("  停用 API Key %s（%s，提示 %s）", key.ID, key.Name, key.KeyHint)
	}
	summary := formatSummary("停用 API Key", "个", disabled, len(keys), already)
	return disabled, summary, nil
}

// runStopQueues 停止租户的全部任务队列。
func (o *Orchestrator) runStopQueues(ctx context.Context) (int, string, error) {
	tenantID := o.cfg.TenantID
	queues, err := o.cfg.Mock.ListQueues(ctx, tenantID)
	if err != nil {
		return 0, "", err
	}
	stopped, already := 0, 0
	for _, q := range queues {
		if q.Status != "running" {
			already++
			continue
		}
		if _, err := o.cfg.Mock.StopQueue(ctx, q.ID); err != nil {
			return stopped, "", err
		}
		stopped++
		o.logf("  停止任务队列 %s（%s，workers=%d）", q.ID, q.Name, q.Workers)
	}
	summary := formatSummary("停止任务队列", "个", stopped, len(queues), already)
	return stopped, summary, nil
}

// runExport 执行可分段恢复的导出任务。
func (o *Orchestrator) runExport(ctx context.Context) (int, string, error) {
	engine := segjob.New(o.cfg.Store, o.cfg.Faults, o.audit, o.logf)
	job, err := engine.RunExport(ctx, o.cfg.TenantID, o.cfg.SegmentSize)
	if err != nil {
		return segjob.DoneCount(job), "", err
	}
	done := segjob.DoneCount(job)
	summary := "分段导出 " + itoa(done) + "/" + itoa(job.TotalSegs) + " 段 · " + itoa(job.TotalRecords) + " 条记录"
	return done, summary, nil
}

// runDelete 执行可分段恢复的删除任务。
func (o *Orchestrator) runDelete(ctx context.Context) (int, string, error) {
	engine := segjob.New(o.cfg.Store, o.cfg.Faults, o.audit, o.logf)
	job, err := engine.RunDelete(ctx, o.cfg.TenantID, o.cfg.SegmentSize)
	if err != nil {
		return segjob.DoneCount(job), "", err
	}
	done := segjob.DoneCount(job)
	summary := "分段删除 " + itoa(done) + "/" + itoa(job.TotalSegs) + " 段 · " + itoa(job.TotalRecords) + " 条记录"
	return done, summary, nil
}

// runSchedulePurge 写入数据清除计划（安排清除时间与导出包清单）。
func (o *Orchestrator) runSchedulePurge(_ context.Context) (int, string, error) {
	var exportJob *state.SegmentJob
	var job state.SegmentJob
	if err := state.LoadJSON(o.cfg.Store.JobPath(o.cfg.TenantID, "export"), &job); err == nil {
		exportJob = &job
	} else if !os.IsNotExist(err) {
		return 0, "", err
	}
	// PurgeDelay 为 0 表示计划立即到期（可随后执行 purge）；CLI 默认 720h。
	delay := o.cfg.PurgeDelay
	schedule, err := purge.Schedule(o.cfg.Store, o.cfg.TenantID, exportJob, delay, o.now())
	if err != nil {
		return 0, "", err
	}
	summary := "已安排数据清除 " + schedule.PurgeID +
		" · 计划 " + schedule.ScheduledAt.Local().Format("2006-01-02 15:04") +
		" 执行 · 导出包 " + itoa(schedule.ExportSegments) + " 个"
	return schedule.ExportSegments, summary, nil
}

// formatSummary 生成“本次动作数 / 样本总数（此前已完成数）”的最小摘要。
func formatSummary(action, unit string, acted, total, already int) string {
	s := action + " " + itoa(acted) + " " + unit +
		"（本地 mock 样本共 " + itoa(total) + " " + unit
	if already > 0 {
		s += "，恢复时跳过已处置 " + itoa(already) + " " + unit
	}
	return s + "）"
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
