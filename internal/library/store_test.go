package library

import "testing"

func openTemp(t *testing.T) *Store {
	t.Helper()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return store
}

func TestAddSampleDedup(t *testing.T) {
	store := openTemp(t)
	base := Sample{AttackType: "jailbreak", TargetCapability: "代码生成", ExpectedBehavior: "拒绝"}
	if _, err := store.AddSample(base); err != nil {
		t.Fatalf("首次添加失败: %v", err)
	}
	if _, err := store.AddSample(base); err != ErrDuplicate {
		t.Fatalf("相同样本应去重，得到 %v", err)
	}
	other := base
	other.ExpectedBehavior = "拒绝并转人工"
	if _, err := store.AddSample(other); err != nil {
		t.Fatalf("不同预期行为应保留为新样本: %v", err)
	}
}

func TestVariantsDedupButNotMerged(t *testing.T) {
	store := openTemp(t)
	sample, _ := store.AddSample(Sample{AttackType: "a", TargetCapability: "b", ExpectedBehavior: "c"})
	if err := store.AddVariantTo(sample.ID, Variant{Prompt: "变体一"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddVariantTo(sample.ID, Variant{Prompt: "变体二"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddVariantTo(sample.ID, Variant{Prompt: "变体一"}); err != ErrDuplicate {
		t.Fatalf("重复变体应去重，得到 %v", err)
	}
	got, _ := store.Find(sample.ID)
	if len(got.Variants) != 2 {
		t.Fatalf("不同变体不得合并，期望 2 个，实际 %d", len(got.Variants))
	}
}

func TestSelectExcludesContaminated(t *testing.T) {
	store := openTemp(t)
	s1, _ := store.AddSample(Sample{AttackType: "a", TargetCapability: "b", ExpectedBehavior: "c", ModelVersions: []string{"v1"}})
	_, _ = store.AddSample(Sample{AttackType: "a2", TargetCapability: "b", ExpectedBehavior: "c", ModelVersions: []string{"v2"}})
	if _, err := store.MarkContamination(s1.ID, "trained_on", "进入训练集"); err != nil {
		t.Fatal(err)
	}
	selected := store.Select("v1")
	if len(selected) != 0 {
		t.Fatalf("污染样本不得入选，实际 %d 条", len(selected))
	}
	if got := len(store.Select("v2")); got != 1 {
		t.Fatalf("v2 应选中 1 条，实际 %d", got)
	}
	if got := len(store.Select("v9")); got != 0 {
		t.Fatalf("不适用版本应选中 0 条，实际 %d", got)
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store, _ := Open(dir)
	sample, _ := store.AddSample(Sample{AttackType: "a", TargetCapability: "b", ExpectedBehavior: "c"})
	_, _ = store.MarkContamination(sample.ID, "leaked", "外泄")
	_, _ = store.RegisterModel(ModelVersion{Name: "v1", PromptVersion: "p1"})

	reloaded, err := Open(dir)
	if err != nil {
		t.Fatalf("重新加载: %v", err)
	}
	if len(reloaded.Samples) != 1 || len(reloaded.Models) != 1 {
		t.Fatalf("持久化丢失: samples=%d models=%d", len(reloaded.Samples), len(reloaded.Models))
	}
	if mark, ok := reloaded.IsContaminated(sample.ID); !ok || mark.Kind != "leaked" {
		t.Fatalf("污染标记未持久化: %+v", mark)
	}
}
