package degrade

import "time"

// Policy controls hysteresis, reverse-order release and task migration.
type Policy struct {
	TriggerSamples    int
	MinTransitionGap  time.Duration
	RecoveryHold      time.Duration
	ReleaseInterval   time.Duration
	ReleaseDwell      time.Duration
	InitialReleasePct int
	ReleaseStepPct    int
	TaskStepGap       time.Duration
}

// DefaultPolicy keeps a demo-friendly cadence while still enforcing
// two-window triggers and one-rung transitions.
func DefaultPolicy() Policy {
	return Policy{
		TriggerSamples:    2,
		MinTransitionGap:  4 * time.Second,
		RecoveryHold:      6 * time.Second,
		ReleaseInterval:   2 * time.Second,
		ReleaseDwell:      2 * time.Second,
		InitialReleasePct: 20,
		ReleaseStepPct:    20,
		TaskStepGap:       2 * time.Second,
	}
}

type PolicyView struct {
	TriggerSamples         int     `json:"triggerSamples"`
	MinTransitionSeconds   float64 `json:"minTransitionSeconds"`
	RecoveryHoldSeconds    float64 `json:"recoveryHoldSeconds"`
	ReleaseIntervalSeconds float64 `json:"releaseIntervalSeconds"`
	ReleaseDwellSeconds    float64 `json:"releaseDwellSeconds"`
	InitialReleasePct      int     `json:"initialReleasePct"`
	ReleaseStepPct         int     `json:"releaseStepPct"`
	TaskStepGapSeconds     float64 `json:"taskStepGapSeconds"`
	RecoveryOrder          []int   `json:"recoveryOrder"`
	ReverseRelease         bool    `json:"reverseRelease"`
	MaxLevelsPerTransition int     `json:"maxLevelsPerTransition"`
	TaskRule               string  `json:"taskRule"`
}

func (p Policy) View() PolicyView {
	return PolicyView{
		TriggerSamples:         p.TriggerSamples,
		MinTransitionSeconds:   p.MinTransitionGap.Seconds(),
		RecoveryHoldSeconds:    p.RecoveryHold.Seconds(),
		ReleaseIntervalSeconds: p.ReleaseInterval.Seconds(),
		ReleaseDwellSeconds:    p.ReleaseDwell.Seconds(),
		InitialReleasePct:      p.InitialReleasePct,
		ReleaseStepPct:         p.ReleaseStepPct,
		TaskStepGapSeconds:     p.TaskStepGap.Seconds(),
		RecoveryOrder:          []int{5, 4, 3, 2, 1, 0},
		ReverseRelease:         true,
		MaxLevelsPerTransition: 1,
		TaskRule:               "运行中任务每次最多迁移一级，不会从停止工具直接跳到只读结果。",
	}
}

// Transition is an immutable audit event shown in the UI and archive.
type Transition struct {
	At         time.Time `json:"at"`
	Direction  string    `json:"direction"`
	FromLevel  Level     `json:"fromLevel"`
	FromName   string    `json:"fromName"`
	ToLevel    Level     `json:"toLevel"`
	ToName     string    `json:"toName"`
	Reason     string    `json:"reason"`
	UserImpact string    `json:"userImpact"`
}

// Task demonstrates the running-task anti-skip guard.
type Task struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	StartedAt      time.Time `json:"startedAt"`
	EffectiveLevel Level     `json:"effectiveLevel"`
	EffectiveStage string    `json:"effectiveStage"`
	Status         string    `json:"status"`
	StatusLabel    string    `json:"statusLabel"`
	LastMigration  time.Time `json:"lastMigration"`
}

// RecoveryView reports the current capacity ramp, if any.
type RecoveryView struct {
	Active           bool    `json:"active"`
	NextLevel        Level   `json:"nextLevel"`
	ReleasePct       int     `json:"releasePct"`
	HoldRemainingSec float64 `json:"holdRemainingSec"`
	ReleaseStepPct   int     `json:"releaseStepPct"`
	ReverseOrder     bool    `json:"reverseOrder"`
	Summary          string  `json:"summary"`
}

type PendingView struct {
	TargetLevel Level `json:"targetLevel"`
	Samples     int   `json:"samples"`
	Required    int   `json:"required"`
}

// Snapshot is the single read model shared by API, UI and JSON archive.
type Snapshot struct {
	GeneratedAt     time.Time    `json:"generatedAt"`
	Level           Level        `json:"level"`
	Stage           Stage        `json:"stage"`
	Since           time.Time    `json:"since"`
	DurationSeconds int64        `json:"durationSeconds"`
	TargetLevel     Level        `json:"targetLevel"`
	ReleasePct      int          `json:"releasePct"`
	HealthScore     float64      `json:"healthScore"`
	Observation     Observation  `json:"observation"`
	Recovery        RecoveryView `json:"recovery"`
	Pending         *PendingView `json:"pending,omitempty"`
	Tasks           []Task       `json:"tasks"`
	History         []Transition `json:"history"`
	Policy          PolicyView   `json:"policy"`
}
