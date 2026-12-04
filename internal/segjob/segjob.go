// Package segjob 实现可分段、可恢复的导出与删除任务。
// 每个分段的状态、尝试次数、校验和与失败原因都写入 jobs/*.json 检查点；
// 进程中断或失败后再次执行会跳过已完成分段，从首个未完成分段继续。
package segjob

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"tenantdeactivate/internal/audit"
	"tenantdeactivate/internal/state"
)

// ErrInjectedFault 标记由故障计划注入的模拟失败，便于调用方与测试识别。
var ErrInjectedFault = errors.New("注入故障")

// SegmentError 携带分段任务失败的定位信息（任务类型、段下标、尝试次数）。
type SegmentError struct {
	Kind    string
	Index   int
	Attempt int
	Err     error
}

func (e *SegmentError) Error() string { return e.Err.Error() }
func (e *SegmentError) Unwrap() error { return e.Err }

// Logf 是进度输出回调；nil 时静默。
type Logf func(format string, args ...any)

// Engine 执行分段导出 / 删除。
type Engine struct {
	Store  *state.Store
	Faults state.FaultPlan
	Audit  *audit.Logger
	Now    func() time.Time
	Logf   Logf
}

// New 创建分段引擎。
func New(store *state.Store, faults state.FaultPlan, aud *audit.Logger, logf Logf) *Engine {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Engine{Store: store, Faults: faults, Audit: aud, Now: time.Now, Logf: logf}
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) log(format string, args ...any) { e.Logf(format, args...) }

func (e *Engine) recordAudit(tenantID, action, stage, result, detail string) {
	if e.Audit != nil {
		_ = e.Audit.Record(tenantID, action, stage, result, detail)
	}
}

// RunExport 执行或恢复分段导出，返回最新检查点。
func (e *Engine) RunExport(ctx context.Context, tenantID string, segmentSize int) (*state.SegmentJob, error) {
	return e.run(ctx, "export", tenantID, segmentSize, e.processExportSegment)
}

// RunDelete 执行或恢复分段删除，返回最新检查点。
func (e *Engine) RunDelete(ctx context.Context, tenantID string, segmentSize int) (*state.SegmentJob, error) {
	return e.run(ctx, "delete", tenantID, segmentSize, e.processDeleteSegment)
}

type segmentProcessor func(ctx context.Context, job *state.SegmentJob, seg *state.SegmentState) (checksum, artifact string, err error)

func (e *Engine) run(ctx context.Context, kind, tenantID string, segmentSize int, process segmentProcessor) (*state.SegmentJob, error) {
	job, err := e.loadOrPlan(kind, tenantID, segmentSize)
	if err != nil {
		return nil, err
	}
	jobPath := e.Store.JobPath(tenantID, kind)
	if job.Failures == nil {
		job.Failures = []state.Failure{}
	}
	if job.Status == state.JobCompleted {
		e.log("分段任务 %s 已完成（%d 段 / %d 条），直接复用检查点", kindLabel(kind), job.TotalSegs, job.TotalRecords)
		return job, nil
	}

	job.Status = state.JobRunning
	job.UpdatedAt = e.now()
	if err := state.SaveJSON(jobPath, job); err != nil {
		return job, err
	}

	for i := range job.Segments {
		if err := ctx.Err(); err != nil {
			return job, err
		}
		seg := &job.Segments[i]
		if seg.Status == state.StageDone {
			e.log("  %s 分段 #%d 已完成，跳过（%d 条）", kindLabel(kind), seg.Index, seg.Records)
			continue
		}

		seg.Attempts++
		seg.Status = state.StageRunning
		seg.Error = ""
		seg.UpdatedAt = e.now()
		job.UpdatedAt = seg.UpdatedAt
		if err := state.SaveJSON(jobPath, job); err != nil {
			return job, err
		}

		if rule, hit := e.Faults.SegmentFault(kind, seg.Index, seg.Attempts); hit {
			msg := fmt.Sprintf("%s分段 #%d 第 %d 次尝试触发注入故障（该规则前 %d 次失败）",
				kindLabel(kind), seg.Index, seg.Attempts, rule.FailTimes)
			failure := state.Failure{Stage: kind + "_segment", Segment: seg.Index, Attempt: seg.Attempts, Error: msg, At: e.now()}
			seg.Status = state.StageFailed
			seg.Error = msg
			seg.UpdatedAt = failure.At
			job.Status = state.JobFailed
			job.Failures = append(job.Failures, failure)
			job.UpdatedAt = failure.At
			_ = state.SaveJSON(jobPath, job)
			e.recordAudit(tenantID, kind+"_segment", kind, state.AuditFailure,
				fmt.Sprintf("segment=%d attempt=%d error=injected_fault", seg.Index, seg.Attempts))
			faultErr := fmt.Errorf("%w: %s", ErrInjectedFault, msg)
			return job, &SegmentError{Kind: kind, Index: seg.Index, Attempt: seg.Attempts, Err: faultErr}
		}

		checksum, artifact, perr := process(ctx, job, seg)
		if perr != nil {
			failure := state.Failure{Stage: kind + "_segment", Segment: seg.Index, Attempt: seg.Attempts, Error: perr.Error(), At: e.now()}
			seg.Status = state.StageFailed
			seg.Error = perr.Error()
			seg.UpdatedAt = failure.At
			job.Status = state.JobFailed
			job.Failures = append(job.Failures, failure)
			job.UpdatedAt = failure.At
			_ = state.SaveJSON(jobPath, job)
			e.recordAudit(tenantID, kind+"_segment", kind, state.AuditFailure,
				fmt.Sprintf("segment=%d attempt=%d error=%s", seg.Index, seg.Attempts, truncate(perr.Error(), 120)))
			return job, &SegmentError{Kind: kind, Index: seg.Index, Attempt: seg.Attempts, Err: perr}
		}

		seg.Status = state.StageDone
		seg.Checksum = checksum
		seg.Artifact = artifact
		seg.Records = len(seg.RecordIDs)
		seg.Error = ""
		seg.UpdatedAt = e.now()
		job.UpdatedAt = seg.UpdatedAt
		if err := state.SaveJSON(jobPath, job); err != nil {
			return job, err
		}
		e.log("  %s 分段 #%d 完成：%d 条记录，校验 %s", kindLabel(kind), seg.Index, len(seg.RecordIDs), shortChecksum(checksum))
		e.recordAudit(tenantID, kind+"_segment", kind, state.AuditSuccess,
			fmt.Sprintf("segment=%d records=%d checksum=%s artifact=%s", seg.Index, len(seg.RecordIDs), shortChecksum(checksum), artifact))
	}

	job.Status = state.JobCompleted
	job.UpdatedAt = e.now()
	if err := state.SaveJSON(jobPath, job); err != nil {
		return job, err
	}
	e.recordAudit(tenantID, kind+"_job", kind, state.AuditSuccess,
		fmt.Sprintf("segments=%d records=%d", job.TotalSegs, job.TotalRecords))
	e.log("分段任务 %s 全部完成：%d 段 / %d 条记录", kindLabel(kind), job.TotalSegs, job.TotalRecords)
	return job, nil
}

func (e *Engine) loadOrPlan(kind, tenantID string, segmentSize int) (*state.SegmentJob, error) {
	path := e.Store.JobPath(tenantID, kind)
	var job state.SegmentJob
	if err := state.LoadJSON(path, &job); err == nil {
		return &job, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	ids, err := e.Store.ListRecordIDs(tenantID)
	if err != nil {
		return nil, fmt.Errorf("列出 %s 数据记录: %w", kind, err)
	}
	if segmentSize <= 0 {
		segmentSize = 5
	}
	now := e.now()
	job = state.SegmentJob{
		TenantID:    tenantID,
		Kind:        kind,
		Status:      state.JobPending,
		SegmentSize: segmentSize,
		Failures:    []state.Failure{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	for start := 0; start < len(ids); start += segmentSize {
		end := min(start+segmentSize, len(ids))
		chunk := append([]string(nil), ids[start:end]...)
		job.Segments = append(job.Segments, state.SegmentState{
			Index:     len(job.Segments),
			Status:    state.StagePending,
			RecordIDs: chunk,
			Records:   len(chunk),
		})
	}
	job.TotalSegs = len(job.Segments)
	job.TotalRecords = len(ids)
	if err := state.SaveJSON(path, &job); err != nil {
		return nil, err
	}
	e.log("已规划 %s 任务：%d 条记录切为 %d 段（每段 %d 条）", kindLabel(kind), len(ids), job.TotalSegs, segmentSize)
	return &job, nil
}

func (e *Engine) processExportSegment(_ context.Context, job *state.SegmentJob, seg *state.SegmentState) (string, string, error) {
	var buf bytes.Buffer
	for _, id := range seg.RecordIDs {
		raw, err := os.ReadFile(filepath.Join(e.Store.RecordDir(job.TenantID), id+".json"))
		if err != nil {
			return "", "", fmt.Errorf("读取导出记录 %s: %w", id, err)
		}
		buf.Write(bytes.TrimSpace(raw))
		buf.WriteByte('\n')
	}
	data := buf.Bytes()
	sum := sha256.Sum256(data)
	checksum := hex.EncodeToString(sum[:])
	name := fmt.Sprintf("segment-%03d.jsonl", seg.Index)
	absPath := filepath.Join(e.Store.ExportDir(job.TenantID), name)
	if err := state.WriteFileAtomic(absPath, data); err != nil {
		return "", "", fmt.Errorf("写入导出分段 #%d: %w", seg.Index, err)
	}
	return checksum, e.Store.RelPath(absPath), nil
}

func (e *Engine) processDeleteSegment(_ context.Context, job *state.SegmentJob, seg *state.SegmentState) (string, string, error) {
	deletedIDs := make([]string, 0, len(seg.RecordIDs))
	for _, id := range seg.RecordIDs {
		recordPath := filepath.Join(e.Store.RecordDir(job.TenantID), id+".json")
		if err := os.Remove(recordPath); err != nil && !os.IsNotExist(err) {
			return "", "", fmt.Errorf("删除记录 %s: %w", id, err)
		}
		deletedIDs = append(deletedIDs, id)
	}
	tombstone := map[string]any{
		"tenant_id":   job.TenantID,
		"kind":        "delete_tombstone",
		"segment":     seg.Index,
		"deleted_ids": deletedIDs,
		"deleted_at":  e.now().UTC(),
	}
	data, err := json.MarshalIndent(tombstone, "", "  ")
	if err != nil {
		return "", "", err
	}
	data = append(data, '\n')
	sum := sha256.Sum256(data)
	checksum := hex.EncodeToString(sum[:])
	name := fmt.Sprintf("segment-%03d.json", seg.Index)
	absPath := filepath.Join(e.Store.DeleteDir(job.TenantID), name)
	if err := state.WriteFileAtomic(absPath, data); err != nil {
		return "", "", fmt.Errorf("写入删除墓碑 #%d: %w", seg.Index, err)
	}
	return checksum, e.Store.RelPath(absPath), nil
}

// DoneCount 返回已完成分段数。
func DoneCount(job *state.SegmentJob) int {
	if job == nil {
		return 0
	}
	done := 0
	for _, seg := range job.Segments {
		if seg.Status == state.StageDone {
			done++
		}
	}
	return done
}

func kindLabel(kind string) string {
	if kind == "export" {
		return "导出"
	}
	return "删除"
}

func shortChecksum(checksum string) string {
	if len(checksum) <= 12 {
		return checksum
	}
	return checksum[:12] + "…"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
