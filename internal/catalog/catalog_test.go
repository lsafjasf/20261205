package catalog

import "testing"

func TestNewRejectsInvalidRegistrations(t *testing.T) {
	targets := []Target{
		{ID: "data.x", Kind: KindData, Name: "x"},
		{ID: "act.y", Kind: KindAction, Name: "y"},
	}
	features := []Feature{
		{ID: "f", TargetIDs: []string{"data.x", "act.y"}},
	}

	if _, err := New(features, targets); err == nil {
		t.Fatal("action target without Irreversible must be rejected")
	}

	targets[1].Irreversible = true
	cat, err := New(features, targets)
	if err != nil {
		t.Fatalf("valid catalog: %v", err)
	}

	got, err := cat.Targets("f")
	if err != nil || len(got) != 2 {
		t.Fatalf("targets = %v err=%v", got, err)
	}
	if owner, ok := cat.FeatureOfTarget("data.x"); !ok || owner != "f" {
		t.Fatalf("owner lookup = %q ok=%v", owner, ok)
	}
}

func TestNewRejectsDanglingAndDuplicateRefs(t *testing.T) {
	baseTargets := []Target{{ID: "data.x", Kind: KindData}}

	if _, err := New(
		[]Feature{{ID: "f", TargetIDs: []string{"missing"}}},
		baseTargets,
	); err == nil {
		t.Fatal("dangling target reference must be rejected")
	}

	if _, err := New(
		[]Feature{{ID: "f", TargetIDs: []string{"data.x", "data.x"}}},
		baseTargets,
	); err == nil {
		t.Fatal("duplicate target in one feature must be rejected")
	}

	dupTargets := []Target{
		{ID: "data.x", Kind: KindData},
		{ID: "data.x", Kind: KindData},
	}
	if _, err := New(nil, dupTargets); err == nil {
		t.Fatal("duplicate target id must be rejected")
	}
}
