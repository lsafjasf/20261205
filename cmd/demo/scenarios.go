package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"crossdevicesync/internal/client"
	"crossdevicesync/internal/mockplan"
	"crossdevicesync/internal/session"
	"crossdevicesync/internal/store"
)

func demoParagraphConflict(oldDevice, newDevice *client.Client, sessionID string) {
	fmt.Println("== 3. 旧设备继续编辑同一篇文档，新设备同时编辑同一段落 ==")

	oldLocal, err := oldDevice.GetSession(sessionID)
	must(err)
	oldLocal.Messages[0].Paragraphs[0].Text = "第一段：旧设备改写的版本"
	oldLocal.Messages[0].UpdatedAt = time.Now().UTC()

	newLocal, err := newDevice.GetSession(sessionID)
	must(err)
	newLocal.Messages[0].Paragraphs[0].Text = "第一段：新设备改写的版本"
	newLocal.Messages[0].Paragraphs = append(newLocal.Messages[0].Paragraphs,
		session.Paragraph{ID: "p-3", Text: "第三段：新设备独立新增", UpdatedAt: time.Now().UTC()})
	newLocal.Messages[0].UpdatedAt = time.Now().UTC()

	oldResp, err := oldDevice.Sync(oldLocal)
	must(err)
	fmt.Printf("旧设备先同步，revision=%d，冲突数=%d\n", oldResp.Session.Revision, len(oldResp.Conflicts))

	newResp, err := newDevice.Sync(newLocal)
	must(err)
	fmt.Printf("新设备后同步，revision=%d，冲突数=%d（同段落双方都改，未静默覆盖）\n",
		newResp.Session.Revision, len(newResp.Conflicts))

	var target *session.Conflict
	for i := range newResp.Conflicts {
		if newResp.Conflicts[i].Kind == session.ConflictParagraph {
			target = &newResp.Conflicts[i]
		}
	}
	if target == nil {
		panic("expected paragraph conflict")
	}
	fmt.Printf("冲突 %s：本地=%q 远端=%q，状态=%s\n",
		target.ID, target.LocalValue, target.RemoteValue, target.Resolution)

	must(newDevice.ResolveConflict(sessionID, target.ID, session.ResolutionRemote))
	conflicts, err := newDevice.Conflicts(sessionID)
	must(err)
	merged, err := newDevice.GetSession(sessionID)
	must(err)
	newDevice.BaseRevision = merged.Revision
	oldDevice.BaseRevision = merged.Revision
	fmt.Printf("冲突页决议为「采用远端」，剩余未解决冲突=%d，段落数=%d（新增段落已合并）\n\n",
		countUnresolved(conflicts), len(merged.Messages[0].Paragraphs))
}

func demoToolSideEffects(oldDevice, newDevice *client.Client, sessionID string) {
	fmt.Println("== 4. 未完成工具步骤恢复：副作用按幂等键合并，不重复执行 ==")

	oldLocal, err := oldDevice.GetSession(sessionID)
	must(err)
	oldLocal.ToolSteps[0].Status = "completed"
	oldLocal.ToolSteps[0].Effects = []session.SideEffect{{
		ID: "eff-1", Kind: "file-written", Fingerprint: "sha256:old-output",
	}}
	oldLocal.ToolSteps[0].UpdatedAt = time.Now().UTC()

	newLocal, err := newDevice.GetSession(sessionID)
	must(err)
	newLocal.ToolSteps[0].Effects = []session.SideEffect{
		{ID: "eff-1", Kind: "file-written", Fingerprint: "sha256:old-output"},
		{ID: "eff-2", Kind: "pr-opened", Fingerprint: "pr-42"},
	}
	newLocal.ToolSteps[0].UpdatedAt = time.Now().UTC()

	_, err = oldDevice.Sync(oldLocal)
	must(err)
	newResp, err := newDevice.Sync(newLocal)
	must(err)

	merged := newResp.Session
	fmt.Printf("工具步骤状态=%s，合并后副作用=%d 个（相同指纹去重，新副作用追加）\n",
		merged.ToolSteps[0].Status, len(merged.ToolSteps[0].Effects))

	for _, c := range newResp.Conflicts {
		if c.Kind == session.ConflictToolEffect {
			fmt.Printf("检测到同键不同指纹的工具副作用冲突 %s，需人工裁决\n", c.ID)
		}
	}
	oldDevice.BaseRevision = merged.Revision
	newDevice.BaseRevision = merged.Revision
	fmt.Println()
}

func demoModelConflict(oldDevice, newDevice *client.Client, sessionID string) {
	fmt.Println("== 5. 两台设备切换到不同模型版本 ==")

	oldLocal, err := oldDevice.GetSession(sessionID)
	must(err)
	oldLocal.ModelVersion = "model-v2"

	newLocal, err := newDevice.GetSession(sessionID)
	must(err)
	newLocal.ModelVersion = "model-v3-experimental"

	_, err = oldDevice.Sync(oldLocal)
	must(err)
	newResp, err := newDevice.Sync(newLocal)
	must(err)

	var target *session.Conflict
	for i := range newResp.Conflicts {
		if newResp.Conflicts[i].Kind == session.ConflictModelVersion {
			target = &newResp.Conflicts[i]
		}
	}
	if target == nil {
		panic("expected model version conflict")
	}
	fmt.Printf("模型版本冲突：本地=%s 远端=%s，保留本地=%s，等待冲突页裁决\n",
		target.LocalValue, target.RemoteValue, newResp.Session.ModelVersion)
	must(newDevice.ResolveConflict(sessionID, target.ID, session.ResolutionLocal))
	merged, err := newDevice.GetSession(sessionID)
	must(err)
	oldDevice.BaseRevision = merged.Revision
	newDevice.BaseRevision = merged.Revision
	fmt.Printf("裁决保留本地后模型版本=%s\n\n", merged.ModelVersion)
}

func demoMockPlan(planner *mockplan.Planner, sessionID, dir string) {
	fmt.Println("== 6. 未完成模型计划仅在本地 mock，不同步到后端 ==")

	plan := &mockplan.Plan{
		SessionID: sessionID,
		DeviceID:  "device-new",
		Steps: []mockplan.PlanStep{
			{ID: "step-1", Description: "阅读附件 brief.pdf", State: mockplan.StateCompleted},
			{ID: "step-2", Description: "生成回复大纲", State: mockplan.StateRunning},
			{ID: "step-3", Description: "调用检索工具补充事实", State: mockplan.StatePending},
		},
	}
	must(planner.UpsertPlan(plan))
	advanced, err := planner.AdvanceStep("device-new", sessionID, "step-2", mockplan.StateCompleted)
	must(err)
	pending, err := planner.PendingSteps("device-new", sessionID)
	must(err)

	fmt.Printf("本地计划共 %d 步，step-2 状态=%s，恢复时仍未完成 %d 步\n",
		len(advanced.Steps), advanced.Steps[1].State, len(pending))
	raw, err := os.ReadFile(filepath.Join(dir, "plans.json"))
	must(err)
	fmt.Printf("计划仅落在本地文件 plans.json（%d 字节），SyncRequest 结构中不包含计划字段\n\n", len(raw))
}

func demoDedupAndJSON(oldDevice *client.Client, st *store.Store, dir string) {
	fmt.Println("== 7. 设备操作日志与最后同步时间去重后落到 JSON ==")

	before, err := oldDevice.DeviceLog()
	must(err)
	beforeCount := len(asSlice(before["operations"]))

	// 用相同 EntryID 重放同一条设备操作：store 层直接丢弃，不产生重复日志。
	replayed := store.Operation{
		EntryID:   "replay-demo-001",
		DeviceID:  oldDevice.DeviceID,
		SessionID: "sess-demo",
		Action:    "replayed_sync",
		At:        time.Now().UTC(),
	}
	must(st.RecordOperation(replayed))
	must(st.RecordOperation(replayed))
	must(st.MarkSync(oldDevice.DeviceID, time.Now().UTC()))

	after, err := oldDevice.DeviceLog()
	must(err)
	afterCount := len(asSlice(after["operations"]))
	fmt.Printf("重放同步前日志=%d 条，重放后=%d 条（幂等去重），最后同步时间=%v\n",
		beforeCount, afterCount, after["lastSyncAt"])

	for _, name := range []string{"sessions.json", "devices.json", "plans.json"} {
		info, err := os.Stat(dir + "/" + name)
		must(err)
		fmt.Printf("落盘文件 %s，%d 字节\n", name, info.Size())
	}
}

func asSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func countUnresolved(conflicts []session.Conflict) int {
	n := 0
	for _, c := range conflicts {
		if c.Resolution == session.ResolutionUnresolved {
			n++
		}
	}
	return n
}
