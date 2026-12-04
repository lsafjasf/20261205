package tokens

import "testing"

func TestCountEmptyAndBasic(t *testing.T) {
	c := New()
	if got := c.Count(""); got != 0 {
		t.Fatalf("空文本应为 0，得到 %d", got)
	}
	// "hello" 5 字符 => ceil(5/4)=2；空格 1；"world" 同理 2 => 5
	if got := c.Count("hello world"); got != 5 {
		t.Fatalf("hello world 应为 5，得到 %d", got)
	}
}

func TestHanEachOneToken(t *testing.T) {
	c := New()
	if got := c.Count("上下文预算"); got != 5 {
		t.Fatalf("5 个汉字应为 5，得到 %d", got)
	}
}

func TestCamelAndUnderscoreSplit(t *testing.T) {
	c := New()
	// ContextBudget => context(7->2) + budget(6->2) = 4
	if got := c.Count("ContextBudget"); got != 4 {
		t.Fatalf("ContextBudget 应为 4，得到 %d", got)
	}
	// tool_result => tool(1) + 下划线标点(1) + result(6->2) = 4
	if got := c.Count("tool_result"); got != 4 {
		t.Fatalf("tool_result 应为 4，得到 %d", got)
	}
}

func TestPunctuationAndEmoji(t *testing.T) {
	c := New()
	// "---" 连续同类标点 1；"!!" 连续同类标点 1 => 2
	if got := c.Count("---!!"); got != 2 {
		t.Fatalf("---!! 应为 2，得到 %d", got)
	}
	// 单个 emoji 1 token
	if got := c.Count("😀"); got != 1 {
		t.Fatalf("emoji 应为 1，得到 %d", got)
	}
}

func TestTokenizeSumEqualsCount(t *testing.T) {
	c := New()
	text := "System: 系统指令 42 tokens; ContextBudget tool_result 🚀 ---"
	spans := c.Tokenize(text)
	sum := 0
	for _, s := range spans {
		if s.Count <= 0 {
			t.Fatalf("片段计费必须为正数: %+v", s)
		}
		sum += s.Count
	}
	if sum != c.Count(text) {
		t.Fatalf("明细之和 %d 不等于 Count %d", sum, c.Count(text))
	}
}

func TestDeterministic(t *testing.T) {
	c := New()
	text := "重复调用必须得到相同结果 allocate reserve 保留空间 128000"
	first := c.Count(text)
	for i := 0; i < 10; i++ {
		if got := c.Count(text); got != first {
			t.Fatalf("第 %d 次计数不一致: %d != %d", i, got, first)
		}
	}
}
