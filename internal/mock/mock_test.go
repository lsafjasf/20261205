package mock

import (
	"reflect"
	"testing"
	"time"

	"retention-sim/internal/retention"
)

func TestBuildIsDeterministicAndComplete(t *testing.T) {
	seed := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	first := Build(seed)
	second := Build(seed)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("mock build is not deterministic")
	}
	if len(first.Tenants) != 3 || len(first.Users) != 6 || len(first.Features) != 4 {
		t.Fatalf("directory sizes = %d/%d/%d", len(first.Tenants), len(first.Users), len(first.Features))
	}
	if len(first.Artifacts) != 6*4*3 {
		t.Fatalf("artifact count = %d", len(first.Artifacts))
	}
	ids := map[string]struct{}{}
	kinds := map[retention.Kind]int{}
	features := map[string]struct{}{}
	for _, artifact := range first.Artifacts {
		if _, exists := ids[artifact.ID]; exists {
			t.Fatalf("duplicate id %s", artifact.ID)
		}
		ids[artifact.ID] = struct{}{}
		kinds[artifact.Kind]++
		features[artifact.FeatureID] = struct{}{}
		if err := artifact.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if kinds[retention.KindPrompt] != 24 || kinds[retention.KindAttachment] != 24 || kinds[retention.KindSummary] != 24 {
		t.Fatalf("kind counts = %+v", kinds)
	}
	if len(features) != 4 {
		t.Fatalf("features represented = %d", len(features))
	}
}

func TestNewStateIsValid(t *testing.T) {
	state := NewState(Build(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)))
	if err := state.Validate(); err != nil {
		t.Fatal(err)
	}
	if state.SchemaVersion != retention.SchemaVersion {
		t.Fatalf("schema version = %d", state.SchemaVersion)
	}
}
