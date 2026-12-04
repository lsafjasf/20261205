package budget

import (
	"contextbudget/internal/tokens"
	"path/filepath"
	"testing"
)

func TestStoreLoadSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.json")
	c := tokens.New()
	store := NewStore(path)

	st, err := store.Load(c)
	if err != nil {
		t.Fatalf("首次加载应种子化: %v", err)
	}
	e := NewEngine(c)
	if _, f := e.Adjust(st, KeyTool, 25000); f != nil {
		t.Fatalf("调整失败: %+v", f)
	}
	if err := store.Save(st); err != nil {
		t.Fatalf("保存失败: %v", err)
	}

	again, err := store.Load(c)
	if err != nil {
		t.Fatalf("再次加载失败: %v", err)
	}
	if e.Block(again, KeyTool).Allocated != 25000 {
		t.Fatal("持久化后的分配量未保留")
	}
	if len(again.Receipts) == 0 {
		t.Fatal("回执必须随状态持久化")
	}
}
