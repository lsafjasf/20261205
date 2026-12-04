package priority

import (
	"testing"

	"experiment-split/internal/experiment"
)

func exp(id string, priorityValue int) *experiment.Experiment {
	return &experiment.Experiment{ID: id, ConflictDomain: "d", Priority: priorityValue, Status: experiment.StatusRunning}
}

func TestResolveByPriority(t *testing.T) {
	r := NewMockResolver(nil)
	winner, losers, rule, _ := r.Resolve("d", []*experiment.Experiment{exp("a", 5), exp("b", 9)})
	if winner.ID != "b" || len(losers) != 1 || losers[0].ID != "a" {
		t.Fatalf("unexpected resolution: winner=%s losers=%v", winner.ID, losers)
	}
	if rule != RulePriority {
		t.Fatalf("rule = %q, want %q", rule, RulePriority)
	}
}

func TestResolveTieBreakByID(t *testing.T) {
	r := NewMockResolver(nil)
	winner, _, rule, _ := r.Resolve("d", []*experiment.Experiment{exp("zeta", 7), exp("alpha", 7)})
	if winner.ID != "alpha" {
		t.Fatalf("tie winner = %s, want alpha", winner.ID)
	}
	if rule != RuleIDTiebreak {
		t.Fatalf("rule = %q, want %q", rule, RuleIDTiebreak)
	}
}

func TestResolveMockOverrideWins(t *testing.T) {
	r := NewMockResolver(map[string]string{"d": "a"})
	winner, _, rule, _ := r.Resolve("d", []*experiment.Experiment{exp("a", 1), exp("b", 99)})
	if winner.ID != "a" {
		t.Fatalf("override winner = %s, want a", winner.ID)
	}
	if rule != RuleMockOverride {
		t.Fatalf("rule = %q, want %q", rule, RuleMockOverride)
	}
	if len(r.Decisions()) != 1 {
		t.Fatalf("decisions not recorded: %d", len(r.Decisions()))
	}
}
