package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// regressionSample 历史误报样本，用于回归，保证三类分流逻辑不回退。
type regressionSample struct {
	Sample ClassificationSample `json:"sample"`
	Expect Category             `json:"expect"`
}

func loadRegression(t *testing.T) []regressionSample {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "regression.json"))
	if err != nil {
		t.Fatalf("read regression samples: %v", err)
	}
	var rs []regressionSample
	if err := json.Unmarshal(data, &rs); err != nil {
		t.Fatalf("parse regression samples: %v", err)
	}
	return rs
}

// TestRegressionCategories 历史误报样本的分类结果必须保持稳定。
func TestRegressionCategories(t *testing.T) {
	a := NewAnalyzer(DefaultRules())
	for _, r := range loadRegression(t) {
		got, _ := a.Classify(r.Sample)
		if got != r.Expect {
			t.Errorf("content %s: got %q, want %q",
				r.Sample.ContentID, got, r.Expect)
		}
	}
}

// TestCategoriesSeparated 三类结论互斥且各自独立成章。
func TestCategoriesSeparated(t *testing.T) {
	a := NewAnalyzer(DefaultRules())
	samples, err := NewMockSource(filepath.Join("mockdata", "samples.json")).Samples()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[Category]int{}
	for _, s := range samples {
		cat, _ := a.Classify(s)
		switch cat {
		case CategoryRealViolation, CategoryContextMisunderstanding, CategoryRuleConflict:
			seen[cat]++
		default:
			t.Errorf("content %s: unknown category %q", s.ContentID, cat)
		}
	}
	for _, c := range []Category{CategoryRealViolation, CategoryContextMisunderstanding, CategoryRuleConflict} {
		if seen[c] == 0 {
			t.Errorf("mock samples do not cover category %q", c)
		}
	}
}

// TestContextDoesNotRestore 补充上下文只记录，不改变工单状态、不恢复内容。
func TestContextDoesNotRestore(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	rules, _ := store.RulesSnapshot()
	store.SeedCases([]ClassificationSample{{
		ContentID: "c-x", Text: "t", Predicted: "violence",
		HitRules: []string{"R-101"}, Labels: []string{"game_chat"},
	}}, NewAnalyzer(rules))

	if err := store.AddContext("FP-0001", "user1", "这是游戏群聊语境"); err != nil {
		t.Fatal(err)
	}
	c := store.Snapshot()[0]
	if c.Status != StatusPending {
		t.Errorf("status changed to %q after context supplement", c.Status)
	}
	if len(c.Contexts) != 1 {
		t.Fatalf("context not recorded: %+v", c.Contexts)
	}

	// 补充上下文必须同步到 JSON 文件。
	reloaded := NewStore(store.dir)
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Snapshot()[0].Contexts; len(got) != 1 || got[0].Text != "这是游戏群聊语境" {
		t.Errorf("context not synced to JSON: %+v", got)
	}
}

// TestReviewUpdatesRulesAndExceptions 复核通过后按分类更新规则或例外。
func TestReviewUpdatesRulesAndExceptions(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	rules, _ := store.RulesSnapshot()
	store.SeedCases([]ClassificationSample{
		{ContentID: "c-mis", Predicted: "violence", HitRules: []string{"R-101"}, Labels: []string{"game_chat"}},
		{ContentID: "c-conflict", Predicted: "illegal_goods", HitRules: []string{"R-401", "R-102"}, Labels: []string{"policy"}},
		{ContentID: "c-real", Predicted: "scam", HitRules: []string{"R-301"}, Labels: []string{"scam"}},
	}, NewAnalyzer(rules))

	// 上下文误解 → 复核通过 → 新增例外。
	if err := store.Review("FP-0001", "rev", CategoryContextMisunderstanding, true, "确认误判"); err != nil {
		t.Fatal(err)
	}
	// 规则冲突 → 复核通过 → allow 规则收紧为 review。
	if err := store.Review("FP-0002", "rev", CategoryRuleConflict, true, "冲突已裁定"); err != nil {
		t.Fatal(err)
	}
	// 真实违规 → 确认，不产生例外。
	if err := store.Review("FP-0003", "rev", CategoryRealViolation, true, "维持处置"); err != nil {
		t.Fatal(err)
	}

	gotRules, exceptions := store.RulesSnapshot()
	if len(exceptions) != 1 || exceptions[0].RuleID != "R-101" {
		t.Errorf("exceptions = %+v, want one exception on R-101", exceptions)
	}
	for _, r := range gotRules {
		if r.ID == "R-102" && r.Action != "review" {
			t.Errorf("R-102 action = %q, want review after conflict resolution", r.Action)
		}
	}
	cases := store.Snapshot()
	if cases[2].Status != StatusConfirmed {
		t.Errorf("real violation status = %q, want confirmed", cases[2].Status)
	}

	// 复核记录同步到 JSON 文件。
	reloaded := NewStore(store.dir)
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Snapshot()[0].Reviews; len(got) != 1 || !got[0].Approved {
		t.Errorf("review record not synced to JSON: %+v", got)
	}
	if _, reExceptions := reloaded.RulesSnapshot(); len(reExceptions) != 1 {
		t.Errorf("exceptions not synced to JSON: %+v", reExceptions)
	}
}
