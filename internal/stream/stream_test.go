package stream_test

import (
	"context"
	"sync"
	"testing"

	"multimodalchat/internal/stream"
)

func TestConcurrentPublishIsTotallyOrdered(t *testing.T) {
	s := stream.New()
	const goroutines, perG = 20, 50

	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perG; i++ {
				s.Publish("event", "concurrent", nil)
			}
		}()
	}
	wg.Wait()

	events := s.Snapshot()
	if len(events) != goroutines*perG {
		t.Fatalf("expected %d events, got %d", goroutines*perG, len(events))
	}
	for i, event := range events {
		if event.Seq != int64(i+1) {
			t.Fatalf("gap or duplicate sequence at %d: %d", i, event.Seq)
		}
	}
}

func TestSubscribeReplaysThenStreamsLive(t *testing.T) {
	s := stream.New()
	s.Publish("text", "first", nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := s.Subscribe(ctx)

	if (<-ch).Seq != 1 {
		t.Fatal("subscriber must receive replay before live events")
	}
	s.Publish("tool", "second", nil)
	if (<-ch).Seq != 2 {
		t.Fatal("subscriber must receive live event after replay")
	}
}
