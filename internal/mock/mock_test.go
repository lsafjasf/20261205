package mock

import "testing"

func TestLoad(t *testing.T) {
	store, err := Load("../../data")
	if err != nil {
		t.Fatalf("Load 返回错误: %v", err)
	}

	if len(store.Citations) != 3 {
		t.Fatalf("期望 3 条引用，got %d", len(store.Citations))
	}
	if store.Citations[0].Title == "" || store.Citations[0].URL == "" {
		t.Fatal("引用应包含可读标题与链接")
	}

	if store.Waiting.Label != "等待中" {
		t.Fatalf("等待状态文本不正确: %+v", store.Waiting)
	}

	item, ok := store.Error("tool_timeout")
	if !ok || item.Label != "失败" || item.Hint == "" {
		t.Fatalf("错误 mock 文本不完整: %+v ok=%v", item, ok)
	}

	if _, ok := store.Error("missing"); ok {
		t.Fatal("不存在的错误 code 应返回 ok=false")
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("缺少 mock 文件时应返回错误")
	}
}
