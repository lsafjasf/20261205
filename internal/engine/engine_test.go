package engine_test

import (
	"context"
	"testing"
	"time"

	"multimodalchat/internal/app"
	"multimodalchat/internal/attachment"
	"multimodalchat/internal/engine"
)

func newTestEngine(t *testing.T) (*app.Bundle, context.Context) {
	t.Helper()
	bundle, err := app.Build(t.TempDir(), time.Millisecond)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return bundle, context.Background()
}

func TestSharedStreamIsOrdered(t *testing.T) {
	bundle, ctx := newTestEngine(t)
	att := attachment.New("a1", "f.txt", "doc", []byte("hello"), time.Now())

	bundle.Engine.Send(ctx, engine.SendInput{Text: "hi", Attachments: []*attachment.Attachment{att}})
	bundle.Engine.WaitIdle()

	events := bundle.Stream.Snapshot()
	if len(events) < 2 {
		t.Fatalf("expected text + attachment events, got %d", len(events))
	}
	if events[0].Kind != "text" {
		t.Fatalf("text must enter the shared stream first, got %q", events[0].Kind)
	}
	for i := 1; i < len(events); i++ {
		if events[i].Seq <= events[i-1].Seq {
			t.Fatalf("stream sequences not strictly increasing at %d", i)
		}
	}
}

func TestDuplicateAttachmentCreatesNoContext(t *testing.T) {
	bundle, ctx := newTestEngine(t)
	first := attachment.New("a1", "a.bin", "doc", []byte("same-bytes"), time.Now())
	dup := attachment.New("a2", "a-copy.bin", "doc", []byte("same-bytes"), time.Now())

	bundle.Engine.Send(ctx, engine.SendInput{Text: "one", Attachments: []*attachment.Attachment{first}})
	bundle.Engine.WaitIdle()
	bundle.Engine.Send(ctx, engine.SendInput{Text: "two", Attachments: []*attachment.Attachment{dup}})
	bundle.Engine.WaitIdle()

	if dup.Status != attachment.StatusDedupped || dup.Attempts != 0 {
		t.Fatalf("duplicate must be merged without parsing, got status=%s attempts=%d",
			dup.Status, dup.Attempts)
	}
	records, err := bundle.Engine.DedupArchive().Load()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, record := range records {
		if record.DuplicateID == "a2" {
			found = true
		}
	}
	if !found {
		t.Fatal("dedup archive must record the suppressed duplicate")
	}
}

func TestPartialRetryOnlyTouchesFailedFragments(t *testing.T) {
	bundle, ctx := newTestEngine(t)
	flaky := attachment.New("a1", "flaky", "img", []byte("flaky-bytes"), time.Now())
	broken := attachment.New("a2", "broken", "zip", []byte("bad-bytes"), time.Now())
	bundle.Parser.SetMode(flaky.ID, attachment.ModeFlaky)
	bundle.Parser.SetMode(broken.ID, attachment.ModeBroken)

	msgID := bundle.Engine.Send(ctx, engine.SendInput{
		Text:        "x",
		Attachments: []*attachment.Attachment{flaky, broken},
	})
	bundle.Engine.WaitIdle()

	report, err := bundle.Engine.Retry(ctx, msgID)
	if err != nil {
		t.Fatal(err)
	}
	bundle.Engine.WaitIdle()

	if report.Recovered != 1 || report.StillBad != 1 {
		t.Fatalf("unexpected retry report: %+v", report)
	}
	if flaky.Status != attachment.StatusRecovered || flaky.Attempts != 2 {
		t.Fatalf("flaky attachment should recover on second attempt, got %s/%d",
			flaky.Status, flaky.Attempts)
	}
	if broken.Status != attachment.StatusFailed {
		t.Fatalf("broken attachment must remain failed, got %s", broken.Status)
	}

	failures, err := bundle.Engine.FailureArchive().Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(failures) != 3 {
		t.Fatalf("expected 3 failure records (2 initial + 1 retry), got %d", len(failures))
	}
}

func TestRetryMergesReuploadedDuplicate(t *testing.T) {
	bundle, ctx := newTestEngine(t)
	broken := attachment.New("a1", "broken", "zip", []byte("bad-bytes"), time.Now())
	bundle.Parser.SetMode(broken.ID, attachment.ModeBroken)

	msgID := bundle.Engine.Send(ctx, engine.SendInput{
		Text: "x", Attachments: []*attachment.Attachment{broken},
	})
	bundle.Engine.WaitIdle()

	reupload := attachment.New("a1-copy", "broken", "zip", []byte("bad-bytes"), time.Now())
	report, err := bundle.Engine.Retry(ctx, msgID, reupload)
	if err != nil {
		t.Fatal(err)
	}
	bundle.Engine.WaitIdle()

	if report.Merged != 1 {
		t.Fatalf("reupload must be merged, report=%+v", report)
	}
	if reupload.Attempts != 0 {
		t.Fatal("merged reupload must never be parsed")
	}

	msgs := bundle.Engine.Views()
	if len(msgs[0].Parts) != 2 {
		t.Fatalf("retry must not append a new fragment, parts=%d", len(msgs[0].Parts))
	}
}
