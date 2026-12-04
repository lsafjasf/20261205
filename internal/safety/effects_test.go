package safety

import (
	"reflect"
	"testing"

	"toolpolicy/internal/model"
)

func TestDuplicateEffects(t *testing.T) {
	attempts := []model.Attempt{
		{Effects: []model.Effect{{Kind: "ticket.create", Key: "ticket-demo-created"}}},
		{Effects: []model.Effect{{Kind: "ticket.create", Key: "ticket-demo-created"}}},
	}
	got := DuplicateEffects(attempts)
	want := []string{"ticket-demo-created"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("duplicates=%v want %v", got, want)
	}
	if count := EffectCount(attempts); count != 2 {
		t.Fatalf("effect count=%d want 2", count)
	}
}

func TestDistinctEffectsAreNotDuplicates(t *testing.T) {
	attempts := []model.Attempt{
		{Effects: []model.Effect{{Kind: "ticket.create", Key: "first"}}},
		{Effects: []model.Effect{{Kind: "ticket.create", Key: "second"}}},
	}
	if got := DuplicateEffects(attempts); len(got) != 0 {
		t.Fatalf("unexpected duplicates: %v", got)
	}
}
