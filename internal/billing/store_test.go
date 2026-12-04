package billing

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreCreatesAndReloadsJSONState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.json")
	seedRule := baseRule(t, "1.0.0", "2026-01-01T00:00:00Z")
	seedEnd := mustTime(t, "2027-01-01T00:00:00Z")
	seedRule.EffectiveTo = &seedEnd
	seed := []PriceRule{seedRule}
	store, err := OpenStore(path, seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(state *State) error {
		state.Reversals = append(state.Reversals, Reversal{
			ID:               newID("rev"),
			AccountID:        "acct-1",
			CallID:           "call-1",
			OriginalChargeID: "charge-1",
			ToolKind:         ToolKindExternal,
			ToolName:         "web_search",
			ToolVersion:      "2.0.0",
			Result:           ResultFailure,
			Currency:         DefaultCurrency,
			AmountFen:        500,
			Reason:           "failure",
			CreatedAt:        mustTime(t, "2026-12-05T00:00:00Z"),
			Source: Source{
				Type:            SourceFailureReversal,
				CallID:          "call-1",
				OriginalEntryID: "charge-1",
				ToolVersion:     "2.0.0",
				Result:          ResultFailure,
				Reason:          "failure",
			},
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(path, nil)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if err := reopened.View(func(state State) error {
		if len(state.PriceRules) != 1 {
			t.Fatalf("price rules = %d, want 1", len(state.PriceRules))
		}
		rule := state.PriceRules[0]
		if rule.EffectiveFrom.IsZero() {
			t.Fatal("effective_from was not persisted")
		}
		if rule.EffectiveTo == nil || !rule.EffectiveTo.Equal(seedEnd) {
			t.Fatalf("effective_to = %v, want %v", rule.EffectiveTo, seedEnd)
		}
		if len(state.Reversals) != 1 {
			t.Fatalf("reversals = %d, want 1", len(state.Reversals))
		}
		if state.Reversals[0].Source.Type != SourceFailureReversal {
			t.Fatalf("reversal source = %q", state.Reversals[0].Source.Type)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestStoreUpdateRollsBackOnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := OpenStore(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("stop")
	err = store.Update(func(state *State) error {
		state.Adjustments = append(state.Adjustments, Adjustment{ID: "should-not-persist"})
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("update error = %v", err)
	}
	if err := store.View(func(state State) error {
		if len(state.Adjustments) != 0 {
			t.Fatalf("rollback failed: %+v", state.Adjustments)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk State
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatal(err)
	}
	if len(onDisk.Adjustments) != 0 {
		t.Fatalf("failed update reached disk: %+v", onDisk.Adjustments)
	}
}

func TestStoreUpdateRunsCallbackOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := OpenStore(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	if err := store.Update(func(state *State) error {
		calls++
		state.Calls = append(state.Calls, ToolCall{ID: "call-1", CalledAt: time.Now().UTC()})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("update callback called %d times, want 1", calls)
	}
}
