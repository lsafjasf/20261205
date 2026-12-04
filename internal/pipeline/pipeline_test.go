package pipeline

import (
	"errors"
	"testing"
	"time"

	"secfeed/internal/anomaly"
	"secfeed/internal/mask"
	"secfeed/internal/model"
	"secfeed/internal/storage"
)

func newTestPipeline(t *testing.T) *Pipeline {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := mask.New([]byte("pipeline-test-salt"))
	engine, err := anomaly.Load(m)
	if err != nil {
		t.Fatal(err)
	}
	return New(store, m, engine)
}

func TestIngestMasksAndRelatesFiveEventTypes(t *testing.T) {
	p := newTestPipeline(t)
	ts := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)

	types := []string{
		model.TypePrompt, model.TypeRetrieval, model.TypeTool,
		model.TypeResponse, model.TypeManual,
	}
	for i, typ := range types {
		_, err := p.Ingest(IngestRequest{
			CorrelationID: "INC-X",
			Type:          typ,
			Timestamp:     ts.Add(time.Duration(i) * time.Minute),
			Actor:         "alice@example.com",
			Payload: map[string]any{
				"detail": "contact alice@example.com from 10.0.0.12",
				"token":  "sk-live-9f8e7d6c5b4a3210",
			},
		})
		if err != nil {
			t.Fatalf("入库 %s 失败: %v", typ, err)
		}
	}

	view, err := p.ViewCorrelation("INC-X")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Events) != 5 {
		t.Fatalf("时间线应包含 5 类事件，实际 %d", len(view.Events))
	}
	for _, ev := range view.Events {
		if ev.Payload["token"] == "sk-live-9f8e7d6c5b4a3210" {
			t.Fatal("入库载荷未脱敏")
		}
		if ev.Actor == "alice@example.com" {
			t.Fatal("actor 未脱敏")
		}
	}
	// 时间线按时间戳升序。
	for i := 1; i < len(view.Events); i++ {
		if view.Events[i-1].Timestamp.After(view.Events[i].Timestamp) {
			t.Fatal("事件未按时间排序")
		}
	}
	// 同一敏感值在 5 个事件中复用，脱敏后应出现复用令牌。
	if len(view.ReusedTokens) == 0 {
		t.Fatal("应存在跨事件复用的脱敏令牌以保持关系")
	}
}

func TestBackfillNeverOverwrites(t *testing.T) {
	p := newTestPipeline(t)
	original, err := p.Ingest(IngestRequest{
		CorrelationID: "INC-B",
		Type:          model.TypePrompt,
		Timestamp:     time.Now().UTC(),
		Actor:         "soc",
		Payload:       map[string]any{"text": "original prompt"},
	})
	if err != nil {
		t.Fatal(err)
	}

	backfilled, rec, err := p.Backfill(BackfillRequest{
		CorrelationID: "INC-B",
		RefEventID:    original.EventID,
		Type:          model.TypeManual,
		Timestamp:     time.Now().UTC().Add(time.Hour),
		Actor:         "soc",
		Payload:       map[string]any{"text": "late manual note"},
		Reason:        "补录当时遗漏的人工处置",
	})
	if err != nil {
		t.Fatal(err)
	}
	if backfilled.EventID == original.EventID || backfilled.RefEventID != original.EventID {
		t.Fatal("补录必须生成独立事件并引用原事件")
	}
	if backfilled.Source != model.SourceBackfill {
		t.Fatal("补录事件来源标记错误")
	}
	if rec.Action != model.ActionBackfill {
		t.Fatal("版本留痕动作错误")
	}

	view, _ := p.ViewCorrelation("INC-B")
	if len(view.Events) != 2 {
		t.Fatalf("补录后应有 2 条事件，实际 %d", len(view.Events))
	}
	unchanged, _ := p.store.GetEvent(original.EventID)
	if unchanged.Version != 1 || unchanged.Payload["text"] != "original prompt" {
		t.Fatalf("原事件被补录覆盖: %+v", unchanged)
	}
}

func TestRevokeBlockedForConfirmedEvidence(t *testing.T) {
	p := newTestPipeline(t)
	ev, err := p.Ingest(IngestRequest{
		CorrelationID: "INC-E",
		Type:          model.TypeResponse,
		Timestamp:     time.Now().UTC(),
		Actor:         "bot",
		Payload:       map[string]any{"leak": "sk-live-9f8e7d6c5b4a3210"},
	})
	if err != nil {
		t.Fatal(err)
	}

	evidence, err := p.ConfirmEvidence(ev.EventID, "lead", "确认凭据泄露证据")
	if err != nil {
		t.Fatal(err)
	}
	if !evidence.Verified {
		t.Fatal("新确认证据应通过校验")
	}

	if _, _, err := p.Revoke(ev.EventID, "soc", "试图销毁证据"); !errors.Is(err, storage.ErrEvidenceImmutable) {
		t.Fatalf("证据事件必须禁止撤销，实际 %v", err)
	}

	// 普通事件仍可正常撤销并保留版本。
	other, _ := p.Ingest(IngestRequest{
		CorrelationID: "INC-E",
		Type:          model.TypeRetrieval,
		Timestamp:     time.Now().UTC().Add(time.Minute),
		Actor:         "bot",
		Payload:       map[string]any{"q": "select *"},
	})
	revoked, rec, err := p.Revoke(other.EventID, "soc", "误报检索")
	if err != nil {
		t.Fatal(err)
	}
	if revoked.Status != model.StatusRevoked || rec.Snapshot == nil {
		t.Fatal("撤销应更新状态并保留快照版本")
	}
}

func TestAnomalyCorrelationInView(t *testing.T) {
	p := newTestPipeline(t)
	_, err := p.Ingest(IngestRequest{
		CorrelationID: "INC-2026-0001",
		Type:          model.TypeTool,
		Timestamp:     time.Now().UTC(),
		Actor:         "runner",
		Payload:       map[string]any{"host": "curl http://10.0.0.12/x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := p.ViewCorrelation("INC-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Anomalies) == 0 {
		t.Fatal("事件页应包含本地 mock 的异常关联")
	}
}

func TestInvalidRequests(t *testing.T) {
	p := newTestPipeline(t)
	if _, err := p.Ingest(IngestRequest{CorrelationID: "INC", Type: "unknown"}); err == nil {
		t.Fatal("非法事件类型应报错")
	}
	if _, err := p.Ingest(IngestRequest{Type: model.TypePrompt}); err == nil {
		t.Fatal("缺少关联 ID 应报错")
	}
	if _, err := p.ViewCorrelation("NOPE"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("未知关联 ID 应返回 ErrNotFound，实际 %v", err)
	}
}
