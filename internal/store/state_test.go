package store

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"multimodal-upload/internal/model"
)

func TestStatePersistenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	state, err := NewStateStore(dir)
	if err != nil {
		t.Fatalf("NewStateStore: %v", err)
	}

	att := &model.Attachment{
		ID: "att-1", BatchID: "batch-1", OriginalName: "a.png",
		StoredPath: "image/att-1", Size: 128, Kind: model.KindImage,
		Status: model.StatusParseFailed, Retryable: true, Attempts: 1,
		ErrorAt:   &model.ErrorLocation{Offset: 42, Marker: "MOCK_PARSE_RETRY"},
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := state.Put(att); err != nil {
		t.Fatalf("Put: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("读取状态文件: %v", err)
	}
	var onDisk StateFile
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("状态文件不是合法 JSON: %v", err)
	}
	if onDisk.Attachments["att-1"].ErrorAt.Offset != 42 {
		t.Fatal("损坏位置未写入 JSON")
	}

	reopened, err := NewStateStore(dir)
	if err != nil {
		t.Fatalf("重新加载: %v", err)
	}
	got, ok := reopened.Get("att-1")
	if !ok || got.Status != model.StatusParseFailed || !got.Retryable {
		t.Fatalf("重试状态未恢复: %+v", got)
	}
	if batch := reopened.ListBatch("batch-1"); len(batch) != 1 {
		t.Fatalf("批次索引丢失，得到 %d 条", len(batch))
	}
}

func TestFileStoreRetainsFailedFile(t *testing.T) {
	dir := t.TempDir()
	files, err := NewFileStore(dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer files.Close()

	path, size, err := files.Save("id-1", "image", bytes.NewReader([]byte("hello-world")), 1024)
	if err != nil || size != 11 {
		t.Fatalf("Save: %v size=%d", err, size)
	}
	data, err := files.ReadAll(path)
	if err != nil || string(data) != "hello-world" {
		t.Fatalf("失败文件应保留且可读，得到 %q err=%v", data, err)
	}
}
