// Package purge 安排并执行租户数据清除计划。
// 停用流程在导出 / 删除分段任务完成后写入清除计划；到期后可执行清除导出包。
package purge

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"tenantdeactivate/internal/audit"
	"tenantdeactivate/internal/state"
)

// ErrNotDue 表示清除计划尚未到执行时间。
var ErrNotDue = errors.New("清除计划尚未到期")

// Schedule 在全部数据分段任务完成后创建（或复用）清除计划。
// 审计由编排器阶段统一记录；本函数只负责计划 JSON。
func Schedule(store *state.Store, tenantID string, exportJob *state.SegmentJob, delay time.Duration, now time.Time) (*state.PurgeSchedule, error) {
	path := store.PurgePath(tenantID)
	var existing state.PurgeSchedule
	if err := state.LoadJSON(path, &existing); err == nil {
		return &existing, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	bundles := make([]string, 0)
	if exportJob != nil {
		for _, seg := range exportJob.Segments {
			if seg.Status == state.StageDone && seg.Artifact != "" {
				bundles = append(bundles, seg.Artifact)
			}
		}
	}
	schedule := &state.PurgeSchedule{
		PurgeID:        newPurgeID(tenantID, now),
		TenantID:       tenantID,
		Status:         state.PurgeScheduled,
		ScheduledAt:    now.Add(delay),
		CreatedAt:      now,
		ExportBundles:  bundles,
		ExportSegments: len(bundles),
		Note:           "租户停用完成后安排的数据清除：源数据已分段删除，导出包按保留期到期清除。",
	}
	if err := state.SaveJSON(path, schedule); err != nil {
		return nil, err
	}
	return schedule, nil
}

// ExecuteDue 执行已到期（或 force）的清除计划：删除导出包并标记完成。
func ExecuteDue(store *state.Store, aud *audit.Logger, tenantID string, now time.Time, force bool) (*state.PurgeSchedule, error) {
	path := store.PurgePath(tenantID)
	var schedule state.PurgeSchedule
	if err := state.LoadJSON(path, &schedule); err != nil {
		return nil, fmt.Errorf("加载清除计划: %w", err)
	}
	if schedule.Status == state.PurgeCompleted {
		return &schedule, nil
	}
	if !force && now.Before(schedule.ScheduledAt) {
		return &schedule, fmt.Errorf("%w: %s 到期", ErrNotDue, schedule.ScheduledAt.Format("2006-01-02 15:04:05"))
	}
	removed := 0
	for _, rel := range schedule.ExportBundles {
		abs := filepath.Join(store.Root, rel)
		if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
			return &schedule, fmt.Errorf("清除导出包 %s: %w", rel, err)
		}
		removed++
	}
	completedAt := now.UTC()
	schedule.Status = state.PurgeCompleted
	schedule.CompletedAt = &completedAt
	if err := state.SaveJSON(path, &schedule); err != nil {
		return &schedule, err
	}
	if aud != nil {
		_ = aud.Record(tenantID, "execute_data_purge", "schedule_data_purge", state.AuditSuccess,
			fmt.Sprintf("purge_id=%s bundles_removed=%d force=%t", schedule.PurgeID, removed, force))
	}
	return &schedule, nil
}

// Load 读取清除计划；不存在返回 nil, nil。
func Load(store *state.Store, tenantID string) (*state.PurgeSchedule, error) {
	var schedule state.PurgeSchedule
	if err := state.LoadJSON(store.PurgePath(tenantID), &schedule); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return &schedule, nil
}

func newPurgeID(tenantID string, now time.Time) string {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("purge-%s-%s-%s", tenantID, now.UTC().Format("20060102T150405Z"), hex.EncodeToString(b[:]))
}
