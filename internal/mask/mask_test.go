package mask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"secfeed/internal/model"
)

func TestStableTokenPreservesRelation(t *testing.T) {
	m := New([]byte("unit-test-salt"))

	t1 := m.Token("email", "alice@example.com")
	t2 := m.Token("email", "alice@example.com")
	t3 := m.Token("email", "bob@example.com")

	if t1 != t2 {
		t.Fatalf("同一原始值必须得到同一令牌: %q != %q", t1, t2)
	}
	if t1 == t3 {
		t.Fatalf("不同原始值必须得到不同令牌")
	}

	// 跨事件出现同一邮箱，脱敏后仍指向同一令牌，事件关系得以保持。
	ev1 := model.Event{Payload: map[string]any{"to": "mail to alice@example.com now"}}
	ev2 := model.Event{Payload: map[string]any{"note": "contact alice@example.com"}}
	masked := m.MaskEvents([]model.Event{ev1, ev2})
	if masked[0].Payload["to"] == ev1.Payload["to"] {
		t.Fatalf("正文邮箱未脱敏")
	}
	to, _ := masked[0].Payload["to"].(string)
	note, _ := masked[1].Payload["note"].(string)
	if !strings.Contains(to, t1) || !strings.Contains(note, t1) {
		t.Fatalf("跨事件同一敏感值应映射为同一令牌 %q: %q / %q", t1, to, note)
	}
}

func TestSensitiveKeyWholeValueMasking(t *testing.T) {
	m := New([]byte("salt"))
	got := m.MaskMap(map[string]any{
		"password":   "hunter2",
		"api_key":    "sk-1234567890",
		"normalText": "hello world",
		"nested": map[string]any{
			"phone": "13800138000",
		},
	})

	if got["password"] == "hunter2" || got["api_key"] == "sk-1234567890" {
		t.Fatalf("敏感键对应值未整体令牌化: %#v", got)
	}
	if got["normalText"] != "hello world" {
		t.Fatalf("普通文本不应被改动")
	}
	nested, ok := got["nested"].(map[string]any)
	if !ok || nested["phone"] == "13800138000" {
		t.Fatalf("嵌套敏感字段未脱敏: %#v", got["nested"])
	}
}

func TestMaskDoesNotMutateInput(t *testing.T) {
	m := New([]byte("salt"))
	original := map[string]any{"email": "alice@example.com"}
	_ = m.MaskMap(original)
	if original["email"] != "alice@example.com" {
		t.Fatalf("脱敏不得修改输入 map")
	}
}

func TestContentPatterns(t *testing.T) {
	m := New([]byte("salt"))
	cases := []string{
		"reach me at alice@example.com",
		"card 6222 0212 3456 7890 used",
		"id 11010119900307123X",
		"call 13800138000",
		"host 10.0.0.12",
		"Authorization: Bearer abc.def-ghi~123",
		`api_key=ABCDEF123456`,
		"freeze key sk-live-9f8e7d6c5b4a3210 now",
	}
	for _, in := range cases {
		out := m.MaskContent(in)
		if out == in {
			t.Errorf("预期脱敏但未命中: %q", in)
		}
	}

	plain := "nothing sensitive here at all"
	if m.MaskContent(plain) != plain {
		t.Errorf("普通文本被误脱敏: %q", plain)
	}
}

func TestSaltPersistence(t *testing.T) {
	dir := t.TempDir()

	salt1, err := LoadOrCreateSalt(dir)
	if err != nil {
		t.Fatal(err)
	}
	salt2, err := LoadOrCreateSalt(filepath.Join(dir))
	if err != nil {
		t.Fatal(err)
	}
	if string(salt1) != string(salt2) {
		t.Fatalf("盐文件应可重复加载并保持一致")
	}
	if info, err := os.Stat(filepath.Join(dir, "mask.salt")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("盐文件权限应为 0600，实际: %v", err)
	}

	// 同一盐值下两个 Masker 产出的令牌一致。
	tokenA := New(salt1).Token("email", "alice@example.com")
	tokenB := New(salt2).Token("email", "alice@example.com")
	if tokenA != tokenB {
		t.Fatalf("相同盐值应产生相同令牌")
	}
}

func TestReusedTokens(t *testing.T) {
	m := New([]byte("salt"))
	m.Token("email", "alice@example.com")
	m.Token("email", "alice@example.com")
	m.Token("email", "once@example.com")

	reused := m.ReusedTokens()
	if len(reused) != 1 {
		t.Fatalf("仅应有 1 个复用令牌，实际 %d", len(reused))
	}
	stats := m.Stats()
	if stats.UniqueTokens != 2 || stats.TotalHits != 3 {
		t.Fatalf("统计不符: %+v", stats)
	}
}
