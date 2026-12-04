package degrade

import (
	"fmt"
	"sync"
	"time"
)

type Engine struct {
	mu              sync.RWMutex
	policy          Policy
	level           Level
	since           time.Time
	target          Level
	releasePct      int
	lastObservation Observation
	hasObservation  bool
	pendingTarget   Level
	pendingSamples  int
	lastTransition  time.Time
	recoverySince   time.Time
	lastRelease     time.Time
	fullReleaseAt   time.Time
	history         []Transition
	tasks           []Task
}

func NewEngine(policy Policy, now time.Time) *Engine {
	engine := &Engine{
		policy:         policy,
		level:          LevelNormal,
		since:          now,
		releasePct:     100,
		lastTransition: now,
		history:        make([]Transition, 0, 16),
	}
	engine.tasks = []Task{
		{ID: "FIN-2041", Title: "季度财报对比", StartedAt: now.Add(-9 * time.Minute), EffectiveLevel: LevelNormal, LastMigration: now},
		{ID: "RES-8820", Title: "竞品资料检索", StartedAt: now.Add(-6 * time.Minute), EffectiveLevel: LevelNormal, LastMigration: now},
		{ID: "SUM-3174", Title: "客服纪要生成", StartedAt: now.Add(-2 * time.Minute), EffectiveLevel: LevelNormal, LastMigration: now},
	}
	engine.refreshTaskLabelsLocked()
	return engine
}

// Evaluate consumes one mock sample. It deliberately performs at most one
// global transition per call, even when the observed target is level 5.
func (e *Engine) Evaluate(o Observation, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if o.At.IsZero() {
		o.At = now
	}
	e.lastObservation = o
	e.hasObservation = true
	e.target = TargetLevel(o)

	switch {
	case e.target > e.level:
		e.evaluateEscalationLocked(o, now)
	case e.target < e.level:
		e.evaluateRecoveryLocked(o, now)
	default:
		e.pendingTarget = 0
		e.pendingSamples = 0
		e.recoverySince = time.Time{}
		e.fullReleaseAt = time.Time{}
		if e.level == LevelNormal {
			e.releasePct = 100
		}
	}
	e.syncTasksLocked(now)
}

func (e *Engine) evaluateEscalationLocked(o Observation, now time.Time) {
	e.recoverySince = time.Time{}
	e.fullReleaseAt = time.Time{}
	if e.pendingTarget == e.target {
		e.pendingSamples++
	} else {
		e.pendingTarget = e.target
		e.pendingSamples = 1
	}
	if e.pendingSamples < e.policy.TriggerSamples {
		return
	}
	if now.Sub(e.lastTransition) < e.policy.MinTransitionGap {
		return
	}

	from := e.level
	e.level++
	e.since = now
	e.lastTransition = now
	e.releasePct = e.policy.InitialReleasePct
	e.lastRelease = now
	e.pendingSamples = 0
	e.appendTransitionLocked(now, from, e.level, DirectionDegrade,
		TriggerReason(o, e.level))
}

func (e *Engine) evaluateRecoveryLocked(o Observation, now time.Time) {
	e.pendingTarget = 0
	e.pendingSamples = 0
	if e.recoverySince.IsZero() {
		e.recoverySince = now
	}
	if now.Sub(e.recoverySince) < e.policy.RecoveryHold {
		return
	}

	if e.releasePct < 100 {
		if now.Sub(e.lastRelease) < e.policy.ReleaseInterval {
			return
		}
		e.releasePct += e.policy.ReleaseStepPct
		if e.releasePct > 100 {
			e.releasePct = 100
		}
		e.lastRelease = now
		if e.releasePct == 100 {
			e.fullReleaseAt = now
		}
		return
	}

	if e.fullReleaseAt.IsZero() {
		e.fullReleaseAt = now
	}
	if now.Sub(e.fullReleaseAt) < e.policy.ReleaseDwell {
		return
	}

	from := e.level
	e.level--
	e.since = now
	e.lastTransition = now
	e.releasePct = e.policy.InitialReleasePct
	e.lastRelease = now
	e.recoverySince = now
	e.fullReleaseAt = time.Time{}
	e.appendTransitionLocked(now, from, e.level, DirectionRelease,
		fmt.Sprintf("健康指标已满足%s入口阈值，按逆序放量回收", StageFor(e.level).Name))
}

func (e *Engine) appendTransitionLocked(now time.Time, from, to Level, direction, reason string) {
	fromStage := StageFor(from)
	toStage := StageFor(to)
	event := Transition{
		At:         now,
		Direction:  direction,
		FromLevel:  from,
		FromName:   fromStage.Name,
		ToLevel:    to,
		ToName:     toStage.Name,
		Reason:     reason,
		UserImpact: toStage.UserImpact,
	}
	e.history = append([]Transition{event}, e.history...)
	if len(e.history) > 40 {
		e.history = e.history[:40]
	}
}

// syncTasksLocked gives every running task its own adjacent-only migration
// gate. The loop intentionally changes a task by at most one level.
func (e *Engine) syncTasksLocked(now time.Time) {
	for i := range e.tasks {
		task := &e.tasks[i]
		if now.Sub(task.LastMigration) < e.policy.TaskStepGap {
			continue
		}
		if task.EffectiveLevel < e.level {
			task.EffectiveLevel++
			task.LastMigration = now
		} else if task.EffectiveLevel > e.level {
			task.EffectiveLevel--
			task.LastMigration = now
		}
	}
	e.refreshTaskLabelsLocked()
}

func (e *Engine) refreshTaskLabelsLocked() {
	for i := range e.tasks {
		task := &e.tasks[i]
		task.EffectiveStage = StageFor(task.EffectiveLevel).Name
		switch {
		case task.EffectiveLevel >= LevelReadOnly:
			task.Status = "read_only"
			task.StatusLabel = "只读可查"
		case task.EffectiveLevel >= LevelGenerationOff:
			task.Status = "paused"
			task.StatusLabel = "已暂停生成"
		default:
			task.Status = "running"
			task.StatusLabel = "运行中"
		}
	}
}

func (e *Engine) Snapshot(now time.Time) Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.snapshotLocked(now)
}

func (e *Engine) snapshotLocked(now time.Time) Snapshot {
	stage := StageFor(e.level)
	recovery := RecoveryView{
		Active:         e.target < e.level,
		ReleasePct:     e.releasePct,
		ReleaseStepPct: e.policy.ReleaseStepPct,
		ReverseOrder:   true,
		Summary:        "恢复按 5→4→3→2→1→0 逆序逐级放量，每级达到 100% 后才进入下一级。",
	}
	if e.level > 0 {
		recovery.NextLevel = e.level - 1
	}
	if recovery.Active {
		hold := e.policy.RecoveryHold - now.Sub(e.recoverySince)
		if hold < 0 {
			hold = 0
		}
		recovery.HoldRemainingSec = round1(hold.Seconds())
	} else {
		recovery.HoldRemainingSec = 0
	}

	var pending *PendingView
	if e.pendingSamples > 0 && e.pendingTarget > e.level {
		pending = &PendingView{
			TargetLevel: e.pendingTarget,
			Samples:     e.pendingSamples,
			Required:    e.policy.TriggerSamples,
		}
	}

	duration := int64(now.Sub(e.since).Seconds())
	if duration < 0 {
		duration = 0
	}
	tasks := make([]Task, len(e.tasks))
	copy(tasks, e.tasks)
	history := make([]Transition, len(e.history))
	copy(history, e.history)
	return Snapshot{
		GeneratedAt:     now,
		Level:           e.level,
		Stage:           stage,
		Since:           e.since,
		DurationSeconds: duration,
		TargetLevel:     e.target,
		ReleasePct:      e.releasePct,
		HealthScore:     e.lastObservation.HealthScore(),
		Observation:     e.lastObservation,
		Recovery:        recovery,
		Pending:         pending,
		Tasks:           tasks,
		History:         history,
		Policy:          e.policy.View(),
	}
}

func (e *Engine) HasObservation() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.hasObservation
}

// Reset returns the engine to the healthy base state and clears audit history.
func (e *Engine) Reset(now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.level = LevelNormal
	e.target = LevelNormal
	e.since = now
	e.releasePct = 100
	e.lastObservation = Observation{}
	e.hasObservation = false
	e.pendingTarget = 0
	e.pendingSamples = 0
	e.lastTransition = now
	e.recoverySince = time.Time{}
	e.lastRelease = now
	e.fullReleaseAt = time.Time{}
	e.history = e.history[:0]
	for i := range e.tasks {
		e.tasks[i].EffectiveLevel = LevelNormal
		e.tasks[i].LastMigration = now
	}
	e.refreshTaskLabelsLocked()
}
