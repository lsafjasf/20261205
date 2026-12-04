package mock

import (
	"contextbudget/internal/tokens"
	"strings"
	"testing"
)

func TestCompressSavesTokens(t *testing.T) {
	m := New(tokens.New())
	in := "用户：这是一段需要压缩的历史。\n\n\n助手：去掉空行和前缀。"
	res := m.Compress(in)
	if res.Failed {
		t.Fatalf("不应失败: %s", res.Error)
	}
	if res.SavedTokens <= 0 {
		t.Fatalf("压缩应节省正数 Token，得到 %d", res.SavedTokens)
	}
	if res.BeforeTokens-res.AfterTokens != res.SavedTokens {
		t.Fatal("前后差值必须与节省值一致")
	}
	if strings.Contains(res.Compressed, "用户：") {
		t.Fatalf("前缀应被压缩移除: %q", res.Compressed)
	}
}

func TestCompressFailureMarker(t *testing.T) {
	m := New(tokens.New())
	res := m.Compress("普通内容 " + FailMarker)
	if !res.Failed || res.Error == "" {
		t.Fatal("失败标记必须触发确定性失败")
	}
	if res.SavedTokens != 0 {
		t.Fatal("失败时不得报告节省 Token")
	}
}
