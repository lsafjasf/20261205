package billing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Store keeps the whole billing state in one JSON document. Mutations operate
// on a copy and are only published after the atomic file replacement succeeds.
type Store struct {
	path  string
	mu    sync.RWMutex
	state State
}

func OpenStore(path string, seed []PriceRule) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("state path is required")
	}
	store := &Store{path: path}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		var state State
		if err := json.Unmarshal(data, &state); err != nil {
			return nil, fmt.Errorf("decode state %s: %w", path, err)
		}
		if err := validateLoadedState(&state); err != nil {
			return nil, fmt.Errorf("validate state %s: %w", path, err)
		}
		store.state = state
		return store, nil
	case os.IsNotExist(err):
		state := State{
			SchemaVersion: CurrentSchemaVersion,
			PriceRules:    make([]PriceRule, 0, len(seed)),
		}
		for _, rule := range seed {
			if _, err := AddPriceRule(&state, rule, time.Now().UTC()); err != nil {
				return nil, fmt.Errorf("seed price rule: %w", err)
			}
		}
		if err := saveState(path, state); err != nil {
			return nil, err
		}
		store.state = state
		return store, nil
	default:
		return nil, fmt.Errorf("read state %s: %w", path, err)
	}
}

func validateLoadedState(state *State) error {
	if state.SchemaVersion == 0 {
		state.SchemaVersion = CurrentSchemaVersion
	}
	if state.SchemaVersion > CurrentSchemaVersion {
		return fmt.Errorf("unsupported schema_version %d", state.SchemaVersion)
	}
	if err := ValidatePriceRules(state.PriceRules); err != nil {
		return err
	}
	sortPriceRules(state.PriceRules)
	return nil
}

// View executes fn against an isolated snapshot of the state.
func (s *Store) View(fn func(State) error) error {
	s.mu.RLock()
	snapshot := cloneState(s.state)
	s.mu.RUnlock()
	return fn(snapshot)
}

// Update applies fn to a copy, persists atomically, then publishes the copy.
// A validation or write failure leaves both memory and disk unchanged.
func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := cloneState(s.state)
	if err := fn(&next); err != nil {
		return err
	}
	next.SchemaVersion = CurrentSchemaVersion
	if err := saveState(s.path, next); err != nil {
		return err
	}
	s.state = next
	return nil
}

func cloneState(state State) State {
	clone := State{
		SchemaVersion: state.SchemaVersion,
		PriceRules:    make([]PriceRule, len(state.PriceRules)),
		Calls:         make([]ToolCall, len(state.Calls)),
		Charges:       make([]Charge, len(state.Charges)),
		Reversals:     make([]Reversal, len(state.Reversals)),
		Adjustments:   make([]Adjustment, len(state.Adjustments)),
	}
	copy(clone.Calls, state.Calls)
	copy(clone.Charges, state.Charges)
	copy(clone.Reversals, state.Reversals)
	copy(clone.Adjustments, state.Adjustments)
	for i, rule := range state.PriceRules {
		clone.PriceRules[i] = rule
		if rule.EffectiveTo != nil {
			to := *rule.EffectiveTo
			clone.PriceRules[i].EffectiveTo = &to
		}
		if rule.ResultPrices != nil {
			prices := make(map[CallResult]int64, len(rule.ResultPrices))
			for result, price := range rule.ResultPrices {
				prices[result] = price
			}
			clone.PriceRules[i].ResultPrices = prices
		}
	}
	return clone
}

func saveState(path string, state State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create state directory: %w", err)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".billing-state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp state: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("chmod temp state: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}

func sortCallsDescending(calls []ToolCall) {
	sort.SliceStable(calls, func(i, j int) bool {
		return calls[i].CalledAt.After(calls[j].CalledAt)
	})
}
