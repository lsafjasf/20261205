package circuit

import (
	"errors"
	"sync"
	"time"
)

// AutoState is the automatic breaker state.
type AutoState string

const (
	StateClosed   AutoState = "closed"    // 正常：请求发往本地 Mock 模型
	StateDegraded AutoState = "degraded"  // 降级：新请求由本地 Mock 兜底
	StateOpen     AutoState = "open"      // 暂停：新请求快速拒绝
	StateHalfOpen AutoState = "half_open" // 恢复试探：稳定窗口观察
)

// Config holds the tunable thresholds and recovery timings.
type Config struct {
	DegradeAfter        int     `json:"degrade_after"`
	PauseAfter          int     `json:"pause_after"`
	CooldownSeconds     float64 `json:"cooldown_seconds"`
	StableWindowSeconds float64 `json:"stable_window_seconds"`
	StableMinRequests   int     `json:"stable_min_requests"`
}

// DefaultConfig matches the UI defaults (3 / 5 / 3s / 4s / 2).
func DefaultConfig() Config {
	return Config{
		DegradeAfter:        3,
		PauseAfter:          5,
		CooldownSeconds:     3,
		StableWindowSeconds: 4,
		StableMinRequests:   2,
	}
}

// Cooldown is the open-state wait before a recovery probe.
func (c Config) Cooldown() time.Duration {
	return time.Duration(c.CooldownSeconds * float64(time.Second))
}

// StableWindow is the observation window that must elapse with enough
// successful probes before the breaker closes.
func (c Config) StableWindow() time.Duration {
	return time.Duration(c.StableWindowSeconds * float64(time.Second))
}

// Validate rejects nonsensical tuning values.
func (c Config) Validate() error {
	if c.DegradeAfter < 1 || c.DegradeAfter > 100 {
		return errors.New("降级阈值 degrade_after 必须在 1..100 之间")
	}
	if c.PauseAfter < 1 || c.PauseAfter > 100 {
		return errors.New("暂停阈值 pause_after 必须在 1..100 之间")
	}
	if c.DegradeAfter > c.PauseAfter {
		return errors.New("降级阈值不能大于暂停阈值")
	}
	if c.CooldownSeconds < 0 || c.CooldownSeconds > 300 {
		return errors.New("冷却时间 cooldown_seconds 必须在 0..300 之间")
	}
	if c.StableWindowSeconds < 0 || c.StableWindowSeconds > 300 {
		return errors.New("稳定窗口 stable_window_seconds 必须在 0..300 之间")
	}
	if c.StableMinRequests < 1 || c.StableMinRequests > 50 {
		return errors.New("稳定成功次数 stable_min_requests 必须在 1..50 之间")
	}
	return nil
}

// Action is the gate decision for one incoming request.
type Action string

const (
	ActionProceed  Action = "proceed"
	ActionFallback Action = "fallback"
	ActionReject   Action = "reject"
)

// Decision describes how the gateway should handle a request.
type Decision struct {
	Action         Action
	EffectiveState string
	AutoState      AutoState
	Source         string // "auto" | "override"
	Reason         string
	Override       *Override
}

// Snapshot is the availability API state payload.
type Snapshot struct {
	UpdatedAt            time.Time  `json:"updated_at"`
	AutoState            AutoState  `json:"auto_state"`
	EffectiveState       string     `json:"effective_state"`
	OverrideActive       bool       `json:"override_active"`
	Override             *Override  `json:"override,omitempty"`
	Config               Config     `json:"config"`
	ConsecutiveFailures  int        `json:"consecutive_failures"`
	ConsecutiveSuccesses int        `json:"consecutive_successes"`
	StableSuccesses      int        `json:"stable_successes"`
	StableElapsedMS      int64      `json:"stable_elapsed_ms"`
	StableRemainingMS    int64      `json:"stable_remaining_ms"`
	CooldownRemainingMS  int64      `json:"cooldown_remaining_ms"`
	TrippedAt            *time.Time `json:"tripped_at,omitempty"`
}

// Controller is the mutex-protected circuit state machine.
type Controller struct {
	mu  sync.Mutex
	cfg Config

	auto          AutoState
	failStreak    int
	successStreak int
	stableOK      int
	stableStart   time.Time
	tripAt        time.Time
	cooldownUntil time.Time

	override *Override
}

// New creates a controller starting closed with the given config.
func New(cfg Config) *Controller {
	if cfg.DegradeAfter == 0 {
		cfg = DefaultConfig()
	}
	return &Controller{cfg: cfg, auto: StateClosed}
}

// UpdateConfig replaces the tuning after validation.
func (c *Controller) UpdateConfig(cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	c.mu.Lock()
	c.cfg = cfg
	c.mu.Unlock()
	return nil
}

// Config returns the current tuning.
func (c *Controller) Config() Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// SetOverride installs the manual override record.
func (c *Controller) SetOverride(o *Override) {
	c.mu.Lock()
	c.override = o
	c.mu.Unlock()
}

// ClearOverride removes the manual override.
func (c *Controller) ClearOverride() {
	c.mu.Lock()
	c.override = nil
	c.mu.Unlock()
}

// CurrentOverride returns a copy of the active-or-last override record.
func (c *Controller) CurrentOverride() *Override {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.override == nil {
		return nil
	}
	clone := *c.override
	return &clone
}

// Reset returns the automatic breaker to closed and clears streaks; the
// manual override and tuning are preserved.
func (c *Controller) Reset() {
	c.mu.Lock()
	c.auto = StateClosed
	c.failStreak = 0
	c.successStreak = 0
	c.stableOK = 0
	c.stableStart = time.Time{}
	c.tripAt = time.Time{}
	c.cooldownUntil = time.Time{}
	c.mu.Unlock()
}

func (c *Controller) closeLocked() {
	c.auto = StateClosed
	c.failStreak = 0
	c.successStreak = 0
	c.stableOK = 0
	c.stableStart = time.Time{}
	c.tripAt = time.Time{}
	c.cooldownUntil = time.Time{}
}

// evaluateLocked advances time-based transitions (open -> half-open after
// cooldown; half-open -> closed once the stable window is satisfied).
func (c *Controller) evaluateLocked(now time.Time) {
	switch c.auto {
	case StateOpen:
		if !c.cooldownUntil.IsZero() && !now.Before(c.cooldownUntil) {
			c.auto = StateHalfOpen
			c.stableOK = 0
			c.stableStart = now
			c.cooldownUntil = time.Time{}
		}
	case StateHalfOpen:
		windowDone := c.stableStart.IsZero() || !now.Before(c.stableStart.Add(c.cfg.StableWindow()))
		if c.stableOK >= c.cfg.StableMinRequests && windowDone {
			c.closeLocked()
		}
	}
}

func (c *Controller) effectiveLocked(now time.Time) string {
	if c.override.Active(now) {
		return "override_" + c.override.Mode
	}
	return string(c.auto)
}

// Snapshot returns the full availability state at now.
func (c *Controller) Snapshot(now time.Time) Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evaluateLocked(now)

	snap := Snapshot{
		UpdatedAt:            now,
		AutoState:            c.auto,
		EffectiveState:       c.effectiveLocked(now),
		OverrideActive:       c.override.Active(now),
		Config:               c.cfg,
		ConsecutiveFailures:  c.failStreak,
		ConsecutiveSuccesses: c.successStreak,
		StableSuccesses:      c.stableOK,
	}
	if c.override != nil {
		clone := *c.override
		snap.Override = &clone
	}
	if !c.cooldownUntil.IsZero() && now.Before(c.cooldownUntil) {
		snap.CooldownRemainingMS = c.cooldownUntil.Sub(now).Milliseconds()
	}
	if c.auto == StateHalfOpen && !c.stableStart.IsZero() {
		elapsed := now.Sub(c.stableStart)
		snap.StableElapsedMS = elapsed.Milliseconds()
		remaining := c.cfg.StableWindow() - elapsed
		if remaining > 0 {
			snap.StableRemainingMS = remaining.Milliseconds()
		}
	}
	if !c.tripAt.IsZero() && c.auto != StateClosed {
		trip := c.tripAt
		snap.TrippedAt = &trip
	}
	return snap
}

// Gate decides how the next request is handled.
func (c *Controller) Gate(now time.Time) Decision {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evaluateLocked(now)

	if c.override.Active(now) {
		d := Decision{
			EffectiveState: "override_" + c.override.Mode,
			AutoState:      c.auto,
			Source:         "override",
			Override:       c.override,
		}
		switch c.override.Mode {
		case OverridePause:
			d.Action = ActionReject
			d.Reason = "人工覆盖（pause）：暂停新请求，断路器强制开路，到期后自动恢复"
		case OverrideDegrade:
			d.Action = ActionFallback
			d.Reason = "人工覆盖（degrade）：强制降级，由本地 Mock 兜底响应"
		default: // healthy
			d.Action = ActionProceed
			d.Reason = "人工覆盖（healthy）：强制恢复正常，请求直发本地 Mock"
		}
		return d
	}

	d := Decision{
		EffectiveState: string(c.auto),
		AutoState:      c.auto,
		Source:         "auto",
	}
	switch c.auto {
	case StateOpen:
		d.Action = ActionReject
		d.Reason = "连续失败达到暂停阈值，新请求被快速拒绝（断路器开路）"
	case StateDegraded:
		d.Action = ActionFallback
		d.Reason = "连续失败触发降级：由本地 Mock 兜底响应"
	default: // closed or half_open: half-open requests act as recovery probes
		d.Action = ActionProceed
	}
	return d
}

// RecordFailure feeds one service-side failure (retry/timeout/schema).
// User cancellations must call RecordCancel instead.
func (c *Controller) RecordFailure(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failStreak++
	c.successStreak = 0

	switch c.auto {
	case StateHalfOpen:
		// A recovery probe failed: reopen and restart the cooldown.
		c.auto = StateOpen
		c.tripAt = now
		c.cooldownUntil = now.Add(c.cfg.Cooldown())
		c.stableOK = 0
		c.stableStart = time.Time{}
	case StateClosed, StateDegraded:
		switch {
		case c.failStreak >= c.cfg.PauseAfter:
			c.auto = StateOpen
			c.tripAt = now
			c.cooldownUntil = now.Add(c.cfg.Cooldown())
			c.stableOK = 0
			c.stableStart = time.Time{}
		case c.failStreak >= c.cfg.DegradeAfter:
			c.auto = StateDegraded
			if c.tripAt.IsZero() {
				c.tripAt = now
				c.cooldownUntil = now.Add(c.cfg.Cooldown())
			}
		}
	}
}

// RecordSuccess feeds one real model success (including recovery probes).
func (c *Controller) RecordSuccess(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.successStreak++

	switch c.auto {
	case StateClosed:
		c.failStreak = 0
	case StateDegraded:
		// A real probe succeeded while serving fallbacks: start the
		// stable recovery window.
		c.auto = StateHalfOpen
		c.failStreak = 0
		c.stableOK = 1
		c.stableStart = now
		c.cooldownUntil = time.Time{}
	case StateHalfOpen:
		c.stableOK++
		windowDone := c.stableStart.IsZero() || !now.Before(c.stableStart.Add(c.cfg.StableWindow()))
		if c.stableOK >= c.cfg.StableMinRequests && windowDone {
			c.closeLocked()
		}
	}
}

// RecordDegradedServe counts a fallback response as a served success without
// advancing the real-model recovery window.
func (c *Controller) RecordDegradedServe() {
	c.mu.Lock()
	c.successStreak++
	c.mu.Unlock()
}

// RecordCancel marks a user cancellation; it never trips the breaker because
// the client, not the model, aborted the request.
func (c *Controller) RecordCancel() {
	// Explicit no-op: cancellations are still ledgered by the budget package.
}

// ShouldRunProbe tells the background prober whether a real mock probe is due.
func (c *Controller) ShouldRunProbe(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evaluateLocked(now)
	if c.override.Active(now) {
		return false
	}
	return c.auto == StateDegraded || c.auto == StateHalfOpen
}
