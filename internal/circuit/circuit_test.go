package circuit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fastConfig() Config {
	return Config{DegradeAfter: 3, PauseAfter: 5, CooldownSeconds: 0.2, StableWindowSeconds: 0.3, StableMinRequests: 2}
}

func TestDegradeAndPauseThresholds(t *testing.T) {
	c := New(DefaultConfig())
	base := time.Unix(1_800_000_000, 0)

	for i := 1; i <= 2; i++ {
		c.RecordFailure(base.Add(time.Duration(i) * time.Second))
	}
	if snap := c.Snapshot(base.Add(2 * time.Second)); snap.AutoState != StateClosed {
		t.Fatalf("after 2 failures auto=%s, want closed", snap.AutoState)
	}

	c.RecordFailure(base.Add(3 * time.Second))
	if snap := c.Snapshot(base.Add(3 * time.Second)); snap.AutoState != StateDegraded {
		t.Fatalf("after 3 failures auto=%s, want degraded", snap.AutoState)
	}
	if d := c.Gate(base.Add(3 * time.Second)); d.Action != ActionFallback {
		t.Fatalf("degraded gate action=%s, want fallback", d.Action)
	}

	for i := 4; i <= 5; i++ {
		c.RecordFailure(base.Add(time.Duration(i) * time.Second))
	}
	snap := c.Snapshot(base.Add(5 * time.Second))
	if snap.AutoState != StateOpen {
		t.Fatalf("after 5 failures auto=%s, want open", snap.AutoState)
	}
	if d := c.Gate(base.Add(5 * time.Second)); d.Action != ActionReject || d.Source != "auto" {
		t.Fatalf("open gate decision=%+v, want auto reject", d)
	}
}

func TestCancelDoesNotTripBreaker(t *testing.T) {
	c := New(DefaultConfig())
	now := time.Now()
	c.RecordCancel()
	snap := c.Snapshot(now)
	if snap.AutoState != StateClosed || snap.ConsecutiveFailures != 0 {
		t.Fatalf("cancel changed circuit: %+v", snap)
	}
}

func TestStableWindowRecovery(t *testing.T) {
	c := New(fastConfig())
	t0 := time.Unix(1_800_001_000, 0)

	// Drive to open with 5 failures at t0.
	for i := 0; i < 5; i++ {
		c.RecordFailure(t0)
	}
	if snap := c.Snapshot(t0); snap.AutoState != StateOpen {
		t.Fatalf("setup state=%s want open", snap.AutoState)
	}

	// Cooldown (0.2s) elapsed -> Gate evaluation moves to half_open.
	t1 := t0.Add(300 * time.Millisecond)
	d := c.Gate(t1)
	if d.AutoState != StateHalfOpen || d.Action != ActionProceed {
		t.Fatalf("after cooldown decision=%+v, want half_open proceed", d)
	}

	// Two stable successes but the 0.3s window has not elapsed yet.
	c.RecordSuccess(t1)
	c.RecordSuccess(t1.Add(50 * time.Millisecond))
	if snap := c.Snapshot(t1.Add(100 * time.Millisecond)); snap.AutoState != StateHalfOpen {
		t.Fatalf("before window elapses state=%s, want half_open", snap.AutoState)
	}

	// Window elapsed with enough successes -> closed and counters reset.
	snap := c.Snapshot(t1.Add(400 * time.Millisecond))
	if snap.AutoState != StateClosed {
		t.Fatalf("after stable window state=%s, want closed", snap.AutoState)
	}
	if snap.ConsecutiveFailures != 0 || snap.StableSuccesses != 0 {
		t.Fatalf("closed snapshot counters not reset: %+v", snap)
	}
}

func TestHalfOpenFailureReopens(t *testing.T) {
	c := New(fastConfig())
	t0 := time.Unix(1_800_002_000, 0)
	for i := 0; i < 5; i++ {
		c.RecordFailure(t0)
	}
	t1 := t0.Add(300 * time.Millisecond)
	c.Gate(t1) // -> half_open
	c.RecordSuccess(t1)
	c.RecordFailure(t1.Add(10 * time.Millisecond))
	snap := c.Snapshot(t1.Add(10 * time.Millisecond))
	if snap.AutoState != StateOpen {
		t.Fatalf("half-open probe failure state=%s, want open", snap.AutoState)
	}
	if snap.CooldownRemainingMS <= 0 {
		t.Fatalf("reopen should restart cooldown, remaining=%dms", snap.CooldownRemainingMS)
	}
}

func TestOverrideEnforcementAndExpiry(t *testing.T) {
	c := New(DefaultConfig())
	now := time.Unix(1_800_003_000, 0)

	future := now.Add(10 * time.Minute)
	c.SetOverride(&Override{Mode: OverridePause, Reason: "incident", Operator: "t", CreatedAt: now, ExpiresAt: future, ExpiresAtUnix: future.Unix(), TTLSeconds: 600})
	snap := c.Snapshot(now)
	if !snap.OverrideActive || snap.EffectiveState != "override_pause" {
		t.Fatalf("active pause override snapshot=%+v", snap)
	}
	if d := c.Gate(now); d.Action != ActionReject || d.Source != "override" {
		t.Fatalf("override gate=%+v, want override reject", d)
	}

	// After expiry the automatic state (closed) is effective again.
	later := future.Add(time.Second)
	snap = c.Snapshot(later)
	if snap.OverrideActive || snap.EffectiveState != "closed" {
		t.Fatalf("expired override snapshot=%+v", snap)
	}
	if d := c.Gate(later); d.Source != "auto" || d.Action != ActionProceed {
		t.Fatalf("after expiry gate=%+v, want auto proceed", d)
	}

	c.ClearOverride()
	if c.CurrentOverride() != nil {
		t.Fatal("ClearOverride did not remove override")
	}
}

func TestConfigValidation(t *testing.T) {
	c := New(DefaultConfig())
	bad := DefaultConfig()
	bad.DegradeAfter = 9
	bad.PauseAfter = 5
	if err := c.UpdateConfig(bad); err == nil {
		t.Fatal("expected validation error for degrade>pause")
	}
	if c.Config().DegradeAfter != 3 {
		t.Fatal("failed validation should not replace config")
	}
	if err := c.UpdateConfig(fastConfig()); err != nil {
		t.Fatalf("fast config rejected: %v", err)
	}
}

func TestOverrideStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "override.json")
	store := NewStore(path)
	if store.FileExists() {
		t.Fatal("file should not exist before save")
	}
	if got, err := store.Load(); err != nil || got != nil {
		t.Fatalf("Load missing = %v,%v want nil,nil", got, err)
	}
	now := time.Now().Truncate(time.Second)
	o := &Override{Mode: OverrideDegrade, Reason: "drill", Operator: "test", CreatedAt: now, ExpiresAt: now.Add(600 * time.Second), ExpiresAtUnix: now.Add(600 * time.Second).Unix(), TTLSeconds: 600}
	if err := store.Save(o); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("override.json not JSON: %v", err)
	}
	for _, key := range []string{"mode", "reason", "operator", "created_at", "expires_at", "expires_at_unix", "ttl_seconds"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("override.json missing key %s", key)
		}
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Mode != OverrideDegrade || loaded.TTLSeconds != 600 || !loaded.ExpiresAt.Equal(o.ExpiresAt) {
		t.Fatalf("round trip mismatch: %+v", loaded)
	}
	if err := store.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if store.FileExists() {
		t.Fatal("file should be removed after Clear")
	}
}
