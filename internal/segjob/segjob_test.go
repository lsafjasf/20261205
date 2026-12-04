package segjob_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tenantdeactivate/internal/audit"
	"tenantdeactivate/internal/seed"
	"tenantdeactivate/internal/segjob"
	"tenantdeactivate/internal/state"
)

func newTestStore(t *testing.T) *state.Store {
	t.Helper()
	store, err := state.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if _, err := seed.Bootstrap(store, "t-seg", "分段测试", 10, 3); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	return store
}

// TestExportResumeAfterRepeatedFaults 验证分段检查点跨“进程”恢复，
// 且故障规则按尝试次数生效：段 #1 前 2 次失败，第 3 次成功。
func TestExportResumeAfterRepeatedFaults(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	aud := audit.New(store)
	plan := state.FaultPlan{Entries: []state.FaultEntry{
		{Target: "export", Segment: 1, FailTimes: 2},
	}}

	engine1 := segjob.New(store, plan, aud, nil)
	job1, err := engine1.RunExport(ctx, "t-seg", 3)
	if !errors.Is(err, segjob.ErrInjectedFault) {
		t.Fatalf("第一次运行应返回注入故障， got %v", err)
	}
	if job1.Status != state.JobFailed || len(job1.Failures) != 1 {
		t.Fatalf("检查点应记录失败: status=%s failures=%d", job1.Status, len(job1.Failures))
	}
	if got := job1.Segments[1].Attempts; got != 1 {
		t.Fatalf("段 #1 尝试次数应为 1， got %d", got)
	}

	// 模拟进程重启：全新引擎实例，从 JSON 检查点加载；同一故障规则仍生效。
	engine2 := segjob.New(store, plan, aud, nil)
	job2, err := engine2.RunExport(ctx, "t-seg", 3)
	if !errors.Is(err, segjob.ErrInjectedFault) {
		t.Fatalf("第二次运行应再次失败， got %v", err)
	}
	if job2.Segments[1].Attempts != 2 || len(job2.Failures) != 2 {
		t.Fatalf("第二次失败后尝试=%d 失败记录=%d", job2.Segments[1].Attempts, len(job2.Failures))
	}

	// 再次重启且故障窗口已过（空计划）：应从段 #1 恢复并跑完。
	engine3 := segjob.New(store, state.FaultPlan{}, aud, nil)
	job3, err := engine3.RunExport(ctx, "t-seg", 3)
	if err != nil {
		t.Fatalf("恢复运行不应失败: %v", err)
	}
	if job3.Status != state.JobCompleted {
		t.Fatalf("任务应完成， status=%s", job3.Status)
	}
	if job3.TotalSegs != 4 || job3.TotalRecords != 10 {
		t.Fatalf("分段规划错误: segs=%d records=%d", job3.TotalSegs, job3.TotalRecords)
	}
	done := 0
	for _, seg := range job3.Segments {
		if seg.Status != state.StageDone {
			t.Fatalf("段 #%d 未完成: %s", seg.Index, seg.Status)
		}
		done++
		// 校验和必须与落盘产物一致。
		data, readErr := os.ReadFile(filepath.Join(store.Root, seg.Artifact))
		if readErr != nil {
			t.Fatalf("读取导出产物 %s: %v", seg.Artifact, readErr)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != seg.Checksum {
			t.Fatalf("段 #%d 校验和不匹配", seg.Index)
		}
	}
	if done != 4 {
		t.Fatalf("完成段数应为 4， got %d", done)
	}

	// 检查点 JSON 中保留了失败原因历史。
	var persisted state.SegmentJob
	if err := state.LoadJSON(store.JobPath("t-seg", "export"), &persisted); err != nil {
		t.Fatalf("加载导出检查点: %v", err)
	}
	if len(persisted.Failures) != 2 {
		t.Fatalf("JSON 中应保留 2 条失败原因， got %d", len(persisted.Failures))
	}

	// 再次运行应直接复用完成检查点。
	job4, err := segjob.New(store, state.FaultPlan{}, aud, nil).RunExport(ctx, "t-seg", 3)
	if err != nil || job4.Status != state.JobCompleted {
		t.Fatalf("重复运行应幂等完成: job=%+v err=%v", job4, err)
	}
}

// TestDeleteSegmentsRemovesRecordsAndTombstones 验证分段删除、墓碑与幂等。
func TestDeleteSegmentsRemovesRecordsAndTombstones(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	engine := segjob.New(store, state.FaultPlan{}, audit.New(store), nil)

	job, err := engine.RunDelete(ctx, "t-seg", 3)
	if err != nil {
		t.Fatalf("RunDelete: %v", err)
	}
	if job.Status != state.JobCompleted {
		t.Fatalf("删除任务应完成: %s", job.Status)
	}
	remaining, err := store.ListRecordIDs("t-seg")
	if err != nil {
		t.Fatalf("ListRecordIDs: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("源记录应全部删除，剩余 %d: %v", len(remaining), remaining)
	}
	for _, seg := range job.Segments {
		tombPath := filepath.Join(store.Root, seg.Artifact)
		data, err := os.ReadFile(tombPath)
		if err != nil {
			t.Fatalf("墓碑文件缺失 %s: %v", seg.Artifact, err)
		}
		var tomb map[string]any
		if err := json.Unmarshal(data, &tomb); err != nil {
			t.Fatalf("墓碑 JSON 解析: %v", err)
		}
		ids, _ := tomb["deleted_ids"].([]any)
		if len(ids) != seg.Records {
			t.Fatalf("段 #%d 墓碑删除数 %d != 分段记录数 %d", seg.Index, len(ids), seg.Records)
		}
	}

	// 再次执行删除：文件已不存在，应幂等成功。
	if _, err := engine.RunDelete(ctx, "t-seg", 3); err != nil {
		t.Fatalf("重复删除应幂等: %v", err)
	}
}
