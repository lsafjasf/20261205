package page_test

import (
	"strings"
	"testing"
	"time"

	"retention-sim/internal/mock"
	"retention-sim/internal/page"
	"retention-sim/internal/retention"
)

func TestRenderPolicyPage(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	state := mock.NewState(mock.Build(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)))
	report, err := retention.BuildPreview(state, state.Policy, now, now, retention.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	html, err := page.Render(report, state.Policy, state.PolicyHistory)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	if !strings.Contains(text, "<!doctype html>") {
		t.Fatal("missing HTML document")
	}
	for _, expected := range []string{
		"敏感对话数据保留策略模拟器",
		"策略矩阵",
		"策略修订历史",
		"按租户预览",
		"按用户预览",
		"按功能预览",
		"用户 u-1002",
		"提示词",
		"派生摘要",
		"不可逆边界",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("page is missing %q", expected)
		}
	}
	if strings.Contains(text, "{{") {
		t.Fatal("unrendered template marker found")
	}
	if strings.Contains(text, "xi      .toolbar") {
		t.Fatal("stray CSS text found")
	}
}
