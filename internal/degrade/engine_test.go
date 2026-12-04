package degrade

import (
	"testing"
	"time"
)

func severeObservation(at time.Time) Observation {
	return Observation{
		At:                  at,
		AvailabilityPct:     22,
		ToolErrorRate:       78,
		ToolLatencyP95MS:    4600,
		ModelErrorRate:      86,
		ContextUsagePct:     92,
		GenerationErrorRate: 91,
		QueueDepth:          50,
	}
}

func healthyObservation(at time.Time) Observation {
	return Observation{
		At:                  at,
		AvailabilityPct:     99.8,
		ToolErrorRate:       1,
		ToolLatencyP95MS:    420,
		ModelErrorRate:      0.7,
		ContextUsagePct:     42,
		GenerationErrorRate: 0.4,
		QueueDepth:          4,
	}
}

func TestLadderDefinesRequiredStages(t *testing.T) {
	ladder := Ladder()
	if len(ladder) != 6 {
		t.Fatalf("ladder has %d entries, want healthy + five degradation stages", len(ladder))
	}
	wantCodes := []string{CodeNormal, CodeToolsOff, CodeFallbackModel, CodeContextReduced, CodeGenerationOff, CodeReadOnly}
	for level, want := range wantCodes {
		stage := StageFor(Level(level))
		if stage.Code != want {
			t.Errorf("level %d code = %q, want %q", level, stage.Code, want)
		}
		if stage.Trigger == "" || len(stage.TriggerConditions) == 0 {
			t.Errorf("%s has no trigger conditions", stage.Name)
		}
		if stage.UserImpact == "" || len(stage.UserImpacts) == 0 {
			t.Errorf("%s has no user impact", stage.Name)
		}
	}
}

func TestTargetLevelUsesWorstTriggeredRung(t *testing.T) {
	tests := []struct {
		name string
		obs  Observation
		want Level
	}{
		{name: "healthy", obs: healthyObservation(time.Time{}), want: LevelNormal},
		{name: "tool errors", obs: Observation{ToolErrorRate: 30, AvailabilityPct: 99}, want: LevelToolsOff},
		{name: "tool latency", obs: Observation{ToolLatencyP95MS: 2000, AvailabilityPct: 99}, want: LevelToolsOff},
		{name: "model errors", obs: Observation{ModelErrorRate: 40, AvailabilityPct: 90}, want: LevelFallbackModel},
		{name: "context pressure", obs: Observation{ContextUsagePct: 94, AvailabilityPct: 80}, want: LevelContextReduced},
		{name: "generation outage", obs: Observation{GenerationErrorRate: 70, AvailabilityPct: 75}, want: LevelGenerationOff},
		{name: "availability outage", obs: Observation{AvailabilityPct: 64, GenerationErrorRate: 20}, want: LevelGenerationOff},
		{name: "read only", obs: severeObservation(time.Time{}), want: LevelReadOnly},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := TargetLevel(test.obs); got != test.want {
				t.Errorf("TargetLevel() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestEscalationNeverSkipsRungs(t *testing.T) {
	now := time.Date(2026, 12, 5, 4, 0, 0, 0, time.UTC)
	engine := NewEngine(DefaultPolicy(), now)
	var transitions []Transition
	lastLevel := engine.Snapshot(now).Level

	for i := 0; i < 12; i++ {
		now = now.Add(5 * time.Second)
		before := engine.Snapshot(now)
		engine.Evaluate(severeObservation(now), now)
		after := engine.Snapshot(now)
		if after.Level > before.Level+1 {
			t.Fatalf("level jumped from %d to %d in one evaluation", before.Level, after.Level)
		}
		for j := range after.Tasks {
			if after.Tasks[j].EffectiveLevel > before.Tasks[j].EffectiveLevel+1 {
				t.Fatalf("task %s jumped from %d to %d",
					after.Tasks[j].ID, before.Tasks[j].EffectiveLevel, after.Tasks[j].EffectiveLevel)
			}
		}
		transitions = after.History
		lastLevel = after.Level
	}
	if lastLevel != LevelReadOnly {
		t.Fatalf("final level = %d, want read-only", lastLevel)
	}
	if len(transitions) != 5 {
		t.Fatalf("got %d transitions, want 5", len(transitions))
	}
	for i := 0; i < len(transitions); i++ {
		event := transitions[len(transitions)-1-i]
		if event.ToLevel != event.FromLevel+1 {
			t.Fatalf("transition %d moved non-adjacently: %d -> %d", i, event.FromLevel, event.ToLevel)
		}
	}
}

func TestRecoveryReleasesInReverseOrder(t *testing.T) {
	now := time.Date(2026, 12, 5, 4, 0, 0, 0, time.UTC)
	engine := NewEngine(DefaultPolicy(), now)
	for i := 0; i < 10; i++ {
		now = now.Add(5 * time.Second)
		engine.Evaluate(severeObservation(now), now)
	}
	if got := engine.Snapshot(now).Level; got != LevelReadOnly {
		t.Fatalf("setup level = %d, want read-only", got)
	}

	var releases []Transition
	for i := 0; i < 80; i++ {
		now = now.Add(2 * time.Second)
		before := engine.Snapshot(now)
		engine.Evaluate(healthyObservation(now), now)
		after := engine.Snapshot(now)
		if after.Level < before.Level {
			if before.Level-after.Level != 1 {
				t.Fatalf("recovery skipped rungs: %d -> %d", before.Level, after.Level)
			}
			if before.ReleasePct < 100 {
				t.Fatalf("recovery dropped level at release %d%%, want 100%%", before.ReleasePct)
			}
			releases = after.History
		}
		if after.Level == LevelNormal {
			break
		}
	}
	snap := engine.Snapshot(now)
	if snap.Level != LevelNormal {
		t.Fatalf("final level = %d, want normal; history=%+v", snap.Level, snap.History)
	}
	if !snap.Recovery.ReverseOrder {
		t.Fatal("recovery policy is not reverse-order")
	}

	releaseCount := 0
	for _, event := range releases {
		if event.Direction != DirectionRelease {
			continue
		}
		releaseCount++
		if event.ToLevel != event.FromLevel-1 {
			t.Fatalf("release moved non-adjacently: %d -> %d", event.FromLevel, event.ToLevel)
		}
	}
	if releaseCount != 5 {
		t.Fatalf("got %d release transitions, want 5", releaseCount)
	}
}
