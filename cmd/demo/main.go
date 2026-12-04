// Command demo runs an in-process end-to-end scenario showing cross-device
// session restore, three-way conflict merging and the local mock plan.
package main

import (
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"time"

	"crossdevicesync/internal/client"
	"crossdevicesync/internal/mockplan"
	"crossdevicesync/internal/server"
	"crossdevicesync/internal/session"
	"crossdevicesync/internal/store"
)

func main() {
	dir := filepath.Join(".", "data-demo-"+time.Now().Format("150405"))
	st, err := store.Open(dir)
	must(err)
	planner, err := mockplan.NewPlanner(dir)
	must(err)
	ts := httptest.NewServer(server.New(st, planner).Handler())
	defer ts.Close()

	oldDevice := &client.Client{BaseURL: ts.URL, DeviceID: "device-old"}
	newDevice := &client.Client{BaseURL: ts.URL, DeviceID: "device-new"}

	now := time.Now().UTC()
	original := &session.Session{
		ID:           "sess-demo",
		ModelVersion: "model-v1",
		Messages: []session.Message{{
			ID:   "msg-1",
			Role: "user",
			Paragraphs: []session.Paragraph{
				{ID: "p-1", Text: "第一段：原始内容", UpdatedAt: now},
				{ID: "p-2", Text: "第二段：共享内容", UpdatedAt: now},
			},
			UpdatedAt: now,
		}},
		Attachments: []session.AttachmentRef{{
			ID: "att-1", Name: "brief.pdf", StorageURI: "s3://bucket/brief.pdf",
			DeviceID: "device-old", UpdatedAt: now,
		}},
		ToolSteps: []session.ToolStep{{
			ID: "tool-1", Tool: "shell.exec", Input: "go test ./...",
			Status:    "running",
			UpdatedAt: now,
		}},
	}

	fmt.Println("== 1. 旧设备创建会话（消息/附件引用/模型版本/未完成工具步骤） ==")
	created, err := oldDevice.CreateSession(original)
	must(err)
	fmt.Printf("已创建会话 %s，revision=%d\n\n", created.ID, created.Revision)

	fmt.Println("== 2. 新设备首次拉取，完成跨设备恢复 ==")
	restored, err := newDevice.GetSession(created.ID)
	must(err)
	newDevice.BaseRevision = restored.Revision
	fmt.Printf("新设备恢复：%d 条消息、%d 个附件引用、模型=%s、工具步骤=%s(%s)\n\n",
		len(restored.Messages), len(restored.Attachments), restored.ModelVersion,
		restored.ToolSteps[0].ID, restored.ToolSteps[0].Status)

	demoParagraphConflict(oldDevice, newDevice, created.ID)
	demoToolSideEffects(oldDevice, newDevice, created.ID)
	demoModelConflict(oldDevice, newDevice, created.ID)
	demoMockPlan(planner, created.ID, dir)
	demoDedupAndJSON(oldDevice, st, dir)

	fmt.Println("演示完成。冲突页可在运行 cmd/server 后访问：")
	fmt.Printf("  GET %s/sessions/%s/conflicts （请求头 Accept: text/html）\n", ts.URL, created.ID)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
