package queue

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"multimodal-upload/internal/config"
	"multimodal-upload/internal/model"
	"multimodal-upload/internal/store"
)

func newHarness(t *testing.T) (*Manager, *store.FileStore, *store.StateStore) {
	t.Helper()
	cfg := config.Default()
	files, err := store.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("FileStore: %v", err)
	}
	state, err := store.NewStateStore(t.TempDir())
	if err != nil {
		t.Fatalf("StateStore: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewManager(cfg, files, state, log), files, state
}

func seedFile(t *testing.T, files *store.FileStore, id string, kind model.MediaKind, content string) string {
	t.Helper()
	path, _, err := files.Save(id, string(kind),
		strings.NewReader(content), 10*1024*1024)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	return path
}

func waitStatus(t *testing.T, state *store.StateStore, id string, want model.AttachmentStatus) *model.Attachment {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if att, ok := state.Get(id); ok && att.Status == want {
			return att
		}
		time.Sleep(20 * time.Millisecond)
	}
	att, _ := state.Get(id)
	t.Fatalf("等待状态 %s 超时，当前 %+v", want, att)
	return nil
}

func TestQueueScanParseAndSingleRetry(t *testing.T) {
	manager, files, state := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.Start(ctx)

	goodPath := seedFile(t, files, "good", model.KindImage, "MOCK_PARSE_RETRY-payload")
	good := &model.Attachment{ID: "good", BatchID: "b1", StoredPath: goodPath,
		Kind: model.KindImage, Format: "png", MaxAttempts: 3}
	if err := manager.Enqueue(good); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	failed := waitStatus(t, state, "good", model.StatusParseFailed)
	if !failed.Retryable || failed.ErrorAt == nil || failed.ErrorAt.Marker != "MOCK_PARSE_RETRY" {
		t.Fatalf("首次解析失败应记录错误位置: %+v", failed)
	}

	if _, err := manager.Retry("good"); err != nil {
		t.Fatalf("Retry: %v", err)
	}
	done := waitStatus(t, state, "good", model.StatusParseSucceeded)
	if done.Attempts != 2 || done.Result["source"] != "local-mock" {
		t.Fatalf("重试后应成功且尝试次数为 2: %+v", done)
	}

	// Corrupted sibling in the same batch is unaffected by the retry.
	badPath := seedFile(t, files, "bad", model.KindImage, "xxMOCK_CORRUPT:yy")
	bad := &model.Attachment{ID: "bad", BatchID: "b1", StoredPath: badPath,
		Kind: model.KindImage, Format: "png", MaxAttempts: 3}
	_ = manager.Enqueue(bad)
	permanent := waitStatus(t, state, "bad", model.StatusFailedPermanent)
	if permanent.ErrorAt == nil || permanent.ErrorAt.Offset != 2 {
		t.Fatalf("损坏位置应保留偏移量: %+v", permanent.ErrorAt)
	}
	if _, err := files.ReadAll(badPath); err != nil {
		t.Fatalf("损坏原文件必须保留: %v", err)
	}
	if att, _ := state.Get("good"); att.Status != model.StatusParseSucceeded {
		t.Fatal("重试单个附件不能影响同批其他附件")
	}
}
