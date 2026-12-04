package routing

import "time"

// Controller 根据健康信号驱动 routing.json 中的逐步放量状态机。
type Controller struct {
	store        *Store
	lastRecovery *RecoveryInfo
}

// NewController 创建放量控制器。
func NewController(store *Store) *Controller {
	return &Controller{store: store}
}

// OnRecovery 在监控层确认“故障→恢复”时调用：进入确认等待期，
// 确认期结束且健康持续达标后才开始第一阶段放量。
func (c *Controller) OnRecovery(info RecoveryInfo) (Config, error) {
	rec := info
	c.lastRecovery = &rec
	now := time.Now().UTC()
	return c.store.Update(func(cfg *Config) {
		from := cfg.Ramp.TrafficPercent
		cfg.Ramp.Mode = "auto"
		cfg.Ramp.Armed = true
		cfg.Ramp.Phase = "confirming"
		cfg.Ramp.StageIndex = -1
		cfg.Ramp.TrafficPercent = cfg.Ramp.HoldPercent
		recoveredAt := info.RecoveredAt.UTC()
		cfg.Ramp.RecoveredAt = &recoveredAt
		cfg.Ramp.StageEnteredAt = nil
		cfg.Ramp.History = append(cfg.Ramp.History, HistoryEntry{
			At: now, FromPercent: from, ToPercent: cfg.Ramp.HoldPercent,
			Reason: "检测到端点恢复（恢复用时 " + formatSeconds(info.RecoverySeconds) + "s），进入健康确认期",
		})
	})
}

// ResumeAuto 在手动调整后恢复自动放量；若已有恢复事件则回到确认期。
func (c *Controller) ResumeAuto() (Config, error) {
	return c.store.Update(func(cfg *Config) {
		cfg.Ramp.Mode = "auto"
		if c.lastRecovery != nil && cfg.Ramp.Armed {
			cfg.Ramp.Phase = "confirming"
			t := c.lastRecovery.RecoveredAt.UTC()
			cfg.Ramp.RecoveredAt = &t
			cfg.Ramp.StageEnteredAt = nil
		} else {
			cfg.Ramp.Phase = "idle"
			cfg.Ramp.Armed = false
		}
		cfg.Ramp.History = append(cfg.Ramp.History, HistoryEntry{
			At: time.Now().UTC(), FromPercent: cfg.Ramp.TrafficPercent,
			ToPercent: cfg.Ramp.TrafficPercent, Reason: "恢复自动放量控制",
		})
	})
}

// SetManualPercent 由查询/管理接口手动设置新请求流量比例并写入 JSON。
func (c *Controller) SetManualPercent(percent int, reason string) (Config, error) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	return c.store.Update(func(cfg *Config) {
		from := cfg.Ramp.TrafficPercent
		cfg.Ramp.Mode = "manual"
		cfg.Ramp.Phase = "manual"
		cfg.Ramp.TrafficPercent = percent
		cfg.Ramp.StageIndex = -1
		cfg.Ramp.StageEnteredAt = nil
		cfg.Ramp.History = append(cfg.Ramp.History, HistoryEntry{
			At: time.Now().UTC(), FromPercent: from, ToPercent: percent,
			Reason: reason,
		})
	})
}

// Tick 由评估循环周期性调用；healthy 表示当前连续探测达标。
// 返回更新后的配置以及本轮是否发生了 JSON 写入。
func (c *Controller) Tick(now time.Time, healthy bool) (Config, bool) {
	cfg := c.store.Get()
	ramp := cfg.Ramp
	if ramp.Mode != "auto" || !ramp.Armed {
		return cfg, false
	}

	switch ramp.Phase {
	case "confirming":
		if !healthy || ramp.RecoveredAt == nil {
			return cfg, false
		}
		confirm := time.Duration(ramp.ConfirmSeconds * float64(time.Second))
		if now.Sub(*ramp.RecoveredAt) < confirm {
			return cfg, false
		}
		return c.advance(now, "健康确认通过，开始第一阶段放量")
	case "ramping":
		if !healthy {
			return c.rollback(now)
		}
		if ramp.StageIndex < 0 || ramp.StageIndex >= len(cfg.Stages) {
			return cfg, false
		}
		stage := cfg.Stages[ramp.StageIndex]
		if stage.DwellSeconds <= 0 || ramp.StageEnteredAt == nil {
			return c.advance(now, "进入下一放量阶段")
		}
		dwell := time.Duration(stage.DwellSeconds * float64(time.Second))
		if now.Sub(*ramp.StageEnteredAt) < dwell {
			return cfg, false
		}
		return c.advance(now, "阶段驻留结束，继续逐步放量")
	case "complete":
		if !healthy {
			return c.rollback(now)
		}
		return cfg, false
	default:
		return cfg, false
	}
}

// advance 进入下一阶段；到达最后一个阶段后标记 complete。
func (c *Controller) advance(now time.Time, reason string) (Config, bool) {
	updated, err := c.store.Update(func(cfg *Config) {
		next := cfg.Ramp.StageIndex + 1
		from := cfg.Ramp.TrafficPercent
		if next >= len(cfg.Stages) {
			cfg.Ramp.Mode = "auto"
			cfg.Ramp.Phase = "complete"
			cfg.Ramp.StageIndex = len(cfg.Stages) - 1
			cfg.Ramp.TrafficPercent = cfg.Stages[len(cfg.Stages)-1].Percent
			t := now.UTC()
			cfg.Ramp.StageEnteredAt = &t
			cfg.Ramp.History = append(cfg.Ramp.History, HistoryEntry{
				At: t, FromPercent: from, ToPercent: cfg.Ramp.TrafficPercent,
				Reason: reason + "：全部阶段完成，流量 100% 切到恢复端点",
				Stage:  cfg.Stages[len(cfg.Stages)-1].Name,
			})
			return
		}
		stage := cfg.Stages[next]
		cfg.Ramp.StageIndex = next
		cfg.Ramp.TrafficPercent = stage.Percent
		t := now.UTC()
		cfg.Ramp.StageEnteredAt = &t
		if next == len(cfg.Stages)-1 && stage.DwellSeconds <= 0 {
			cfg.Ramp.Phase = "complete"
			cfg.Ramp.History = append(cfg.Ramp.History, HistoryEntry{
				At: t, FromPercent: from, ToPercent: stage.Percent,
				Reason: reason + "：最终阶段 100% 且无需驻留，放量完成", Stage: stage.Name,
			})
			return
		}
		cfg.Ramp.Phase = "ramping"
		cfg.Ramp.History = append(cfg.Ramp.History, HistoryEntry{
			At: t, FromPercent: from, ToPercent: stage.Percent,
			Reason: reason, Stage: stage.Name,
		})
	})
	if err != nil {
		return c.store.Get(), false
	}
	return updated, true
}

// rollback 在放量期间健康度恶化时回退一个阶段。
func (c *Controller) rollback(now time.Time) (Config, bool) {
	updated, err := c.store.Update(func(cfg *Config) {
		from := cfg.Ramp.TrafficPercent
		if cfg.Ramp.StageIndex > 0 {
			prev := cfg.Ramp.StageIndex - 1
			stage := cfg.Stages[prev]
			cfg.Ramp.StageIndex = prev
			cfg.Ramp.Phase = "ramping"
			cfg.Ramp.TrafficPercent = stage.Percent
			t := now.UTC()
			cfg.Ramp.StageEnteredAt = &t
			cfg.Ramp.History = append(cfg.Ramp.History, HistoryEntry{
				At: t, FromPercent: from, ToPercent: stage.Percent,
				Reason: "放量期间健康度下降，回退到上一阶段", Stage: stage.Name,
			})
			return
		}
		cfg.Ramp.StageIndex = -1
		cfg.Ramp.Phase = "rolled_back"
		cfg.Ramp.TrafficPercent = cfg.Ramp.HoldPercent
		t := now.UTC()
		cfg.Ramp.StageEnteredAt = &t
		cfg.Ramp.History = append(cfg.Ramp.History, HistoryEntry{
			At: t, FromPercent: from, ToPercent: cfg.Ramp.HoldPercent,
			Reason: "放量期间健康度下降，回退到保持比例",
		})
	})
	if err != nil {
		return c.store.Get(), false
	}
	return updated, true
}

func formatSeconds(v float64) string {
	return time.Duration(v * float64(time.Second)).Round(100 * time.Millisecond).String()
}
