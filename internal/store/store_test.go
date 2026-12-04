package store

import (
	"testing"
	"time"

	"audit-export/internal/atomicx"
	"audit-export/internal/audit"
)

func TestAppendAssignsSeqAndPersists(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 5, 1, 0, 0, 0, time.UTC)
	e1, err := st.Append(audit.Event{EventID: "e1", TraceID: "c1", Kind: audit.KindModel, Timestamp: base})
	if err != nil {
		t.Fatal(err)
	}
	e2, err := st.Append(audit.Event{EventID: "e2", TraceID: "c1", Kind: audit.KindTool, Timestamp: base.Add(time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	if e1.Seq != 1 || e2.Seq != 2 {
		t.Fatalf("seqs = %d,%d want 1,2", e1.Seq, e2.Seq)
	}
	wm := st.Watermark()
	if wm.ThroughSeq != 2 || wm.EventCount != 2 {
		t.Fatalf("watermark wrong: %+v", wm)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.List()) != 2 {
		t.Fatalf("persisted events not reloaded: %d", len(reopened.List()))
	}
	if !atomicx.FileExists(dir + "/events.json") {
		t.Fatal("events.json missing")
	}
}

func TestEventsRangeHalfOpen(t *testing.T) {
	st, _ := Open(t.TempDir())
	for i := 1; i <= 5; i++ {
		if _, err := st.Append(audit.Event{EventID: "e" + string(rune('0'+i)), TraceID: "c", Kind: audit.KindPermission}); err != nil {
			t.Fatal(err)
		}
	}
	got := st.EventsRange(2, 4)
	if len(got) != 2 || got[0].Seq != 3 || got[1].Seq != 4 {
		t.Fatalf("range(2,4] = %+v", got)
	}
	if all := st.EventsRange(0, 0); len(all) != 5 {
		t.Fatalf("range(0,0) should mean all, got %d", len(all))
	}
}

func TestApplyDeletionRemovesOnlyPaths(t *testing.T) {
	st, _ := Open(t.TempDir())
	ev := audit.Event{
		EventID: "evt-1", TraceID: "chain-1", Kind: audit.KindModel,
		Actor: audit.Actor{UserID: "u-1", Email: "a@b.com", Phone: "13800000000"},
		Payload: map[string]any{
			"prompt":  "hello",
			"api_key": "sk-secret",
		},
	}
	if _, err := st.Append(ev); err != nil {
		t.Fatal(err)
	}
	rec := audit.DeletionRecord{
		DeletionID: "del-1", RequestID: "req-1",
		Target:          audit.DeletionTarget{Type: "chain", ID: "chain-1"},
		RequestedFields: []string{"payload.prompt", "actor.email"},
	}
	applied, err := st.ApplyDeletion(rec)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Status != "applied" || applied.EventsAffected != 1 {
		t.Fatalf("record wrong: %+v", applied)
	}
	again, ok := st.Get("evt-1")
	if !ok {
		t.Fatal("event missing")
	}
	if _, exists := again.Payload["prompt"]; exists {
		t.Fatal("payload.prompt should be removed")
	}
	if again.Actor.Email != "" {
		t.Fatal("actor.email should be removed")
	}
	if again.Payload["api_key"] != "sk-secret" {
		t.Fatal("non-requested payload.api_key must be preserved")
	}
	if again.Actor.Phone != "13800000000" {
		t.Fatal("non-requested actor.phone must be preserved")
	}
	if len(st.Deletions()) != 1 {
		t.Fatal("deletion ledger should contain one record")
	}
}

func TestApplyDeletionTargetNotFound(t *testing.T) {
	st, _ := Open(t.TempDir())
	_, err := st.ApplyDeletion(audit.DeletionRecord{
		Target:          audit.DeletionTarget{Type: "chain", ID: "ghost"},
		RequestedFields: []string{"payload.prompt"},
	})
	if err == nil {
		t.Fatal("expected ErrNotFound")
	}
}
