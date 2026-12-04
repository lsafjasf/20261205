package archive

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAddDeduplicatesByID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.json")
	archiver, err := New(path)
	if err != nil {
		t.Fatalf("New 返回错误: %v", err)
	}

	first, err := archiver.Add(Event{ID: "evt-1", Kind: "stream", Text: "你好", CreatedAt: "now"})
	if err != nil || !first {
		t.Fatalf("首次写入应成功，got added=%v err=%v", first, err)
	}

	duplicate, err := archiver.Add(Event{ID: "evt-1", Kind: "stream", Text: "重复", CreatedAt: "now"})
	if err != nil {
		t.Fatalf("重复写入不应报错: %v", err)
	}
	if duplicate {
		t.Fatal("重复 ID 不应被再次归档")
	}

	events := archiver.Events()
	if len(events) != 1 || events[0].Text != "你好" {
		t.Fatalf("归档应只保留首条记录，got %+v", events)
	}
}

func TestPersistAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "events.json")
	archiver, err := New(path)
	if err != nil {
		t.Fatalf("New 返回错误: %v", err)
	}
	if _, err := archiver.Add(Event{ID: "evt-7", Kind: "tool_status", Status: "running"}); err != nil {
		t.Fatalf("Add 返回错误: %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("归档文件应已落盘: %v", err)
	}

	reloaded, err := New(path)
	if err != nil {
		t.Fatalf("重新加载失败: %v", err)
	}
	added, err := reloaded.Add(Event{ID: "evt-7", Kind: "tool_status", Status: "running"})
	if err != nil {
		t.Fatalf("重复写入不应报错: %v", err)
	}
	if added {
		t.Fatal("重载后已存在的 ID 仍应被去重")
	}
}

func TestAddRequiresID(t *testing.T) {
	archiver, err := New(filepath.Join(t.TempDir(), "events.json"))
	if err != nil {
		t.Fatalf("New 返回错误: %v", err)
	}
	if _, err := archiver.Add(Event{Kind: "stream"}); err == nil {
		t.Fatal("缺少 ID 的事件应返回错误")
	}
}
