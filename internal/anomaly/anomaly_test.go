package anomaly

import (
	"testing"
	"time"

	"secfeed/internal/mask"
	"secfeed/internal/model"
)

func TestMatchOnMaskedTokens(t *testing.T) {
	m := mask.New([]byte("anomaly-test-salt"))
	engine, err := Load(m)
	if err != nil {
		t.Fatal(err)
	}

	// 事件中只出现已脱敏的令牌，mock 规则载入时也应完成同样脱敏，
	// 二者在令牌层面仍然可以关联。
	ipToken := m.MaskContent("host 10.0.0.12")
	events := []model.Event{
		{
			EventID:       "EVT-1",
			CorrelationID: "INC-2026-0001",
			Type:          model.TypeTool,
			Timestamp:     time.Now().UTC(),
			Status:        model.StatusActive,
			Payload:       map[string]any{"detail": ipToken},
		},
		{
			EventID:       "EVT-2",
			CorrelationID: "INC-2026-0001",
			Type:          model.TypeResponse,
			Timestamp:     time.Now().UTC(),
			Status:        model.StatusActive,
			Payload:       map[string]any{"note": "no indicators"},
		},
	}

	matches := engine.MatchCorrelation("INC-2026-0001", events)
	if len(matches) == 0 {
		t.Fatal("应至少命中一条 mock 异常规则")
	}

	found := false
	for _, match := range matches {
		if match.Anomaly.Rule == "prompt_injection_chain" {
			found = true
			if len(match.EventIDs) != 1 || match.EventIDs[0] != "EVT-1" {
				t.Fatalf("命中事件集合错误: %v", match.EventIDs)
			}
		}
	}
	if !found {
		t.Fatal("未命中 prompt_injection_chain 规则")
	}

	// 规则指标必须全部是脱敏令牌，不允许残留明文 IP / 邮箱。
	for _, rule := range engine.Rules() {
		for _, indicator := range rule.Indicators {
			if indicator == "10.0.0.12" || indicator == "alice@example.com" {
				t.Fatalf("mock 指标未脱敏: %q", indicator)
			}
		}
	}
}
