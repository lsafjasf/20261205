// Package monitor 持续对模型端点做探测评估，维护滑动窗口指标、
// 健康状态机与故障恢复时间，并把恢复曲线点写入 curve.Store。
package monitor

import (
	"context"
	"math"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"healthpage/internal/curve"
	"healthpage/internal/probe"
)

// Status 是页面展示的健康状态。
type Status string

const (
	StatusUnknown   Status = "unknown"   // 尚无样本
	StatusHealthy   Status = "healthy"   // 连续探测达标
	StatusDegraded  Status = "degraded"  // 出现少量失败但未构成事故
	StatusUnhealthy Status = "unhealthy" // 故障窗口/事故进行中
)

// RecoveryInfo 描述一次故障恢复。
type RecoveryInfo struct {
	StartedAt       time.Time `json:"started_at"`
	RecoveredAt     time.Time `json:"recovered_at"`
	RecoverySeconds float64   `json:"recovery_seconds"`
	FailedSamples   int       `json:"failed_samples"`
	FirstFailureSeq int64     `json:"first_failure_seq"`
	FirstSuccessSeq int64     `json:"first_success_seq"`
}

// Config 控制监控循环与判定阈值。
type Config struct {
	Tick               time.Duration
	DefaultWindow      time.Duration
	MaxSamples         int
	RecentCount        int
	FailThreshold      int
	OKThreshold        int
	TTFTBudgetMS       float64
	Curve              *curve.Store
	TrafficPercentFunc func() int
	PhaseFunc          func() string
	OnRecovery         func(RecoveryInfo)
	OnTick             func(Snapshot)
}

// Metrics 是某个时间窗口内的可核对聚合指标。
type Metrics struct {
	Window          string    `json:"window"`
	WindowStart     time.Time `json:"window_start"`
	Samples         int       `json:"samples"`
	Success         int       `json:"success"`
	RateLimited     int       `json:"rate_limited"`
	StructuralError int       `json:"structural_error"`
	HTTPError       int       `json:"http_error"`
	Timeout         int       `json:"timeout"`
	NetworkError    int       `json:"network_error"`
	SuccessRate     float64   `json:"success_rate"`
	RateLimitRate   float64   `json:"rate_limit_rate"`
	StructuralRate  float64   `json:"structural_rate"`
	TTFTAvgMS       float64   `json:"ttft_avg_ms"`
	TTFTP50MS       float64   `json:"ttft_p50_ms"`
	TTFTP95MS       float64   `json:"ttft_p95_ms"`
	TTFTMaxMS       float64   `json:"ttft_max_ms"`
	LatencyAvgMS    float64   `json:"latency_avg_ms"`
	LatencyP95MS    float64   `json:"latency_p95_ms"`
}

// Snapshot 是健康页总览所需的全部当前状态。
type Snapshot struct {
	Status            Status        `json:"status"`
	Health            float64       `json:"health"`
	GeneratedAt       time.Time     `json:"generated_at"`
	SampleCount       int           `json:"sample_count"`
	FailStreak        int           `json:"fail_streak"`
	OKStreak          int           `json:"ok_streak"`
	IncidentActive    bool          `json:"incident_active"`
	IncidentStartedAt *time.Time    `json:"incident_started_at,omitempty"`
	LastRecovery      *RecoveryInfo `json:"last_recovery,omitempty"`
	LastSample        *probe.Sample `json:"last_sample,omitempty"`
	Metrics           Metrics       `json:"metrics"`
	Recent            Metrics       `json:"recent"`
}

// Monitor 持有样本环与状态机。
type Monitor struct {
	cfg              Config
	prober           *probe.Prober
	probeFunc        func(context.Context, int64) probe.Sample
	seq              atomic.Int64
	evalMu           sync.Mutex
	mu               sync.RWMutex
	samples          []probe.Sample
	status           Status
	health           float64
	failStreak       int
	okStreak         int
	streakStart      time.Time
	incidentActive   bool
	incidentStart    time.Time
	incidentFirstSeq int64
	lastRecovery     *RecoveryInfo
	lastSample       *probe.Sample
	startedAt        time.Time
}

// New 创建监控器。
func New(cfg Config, prober *probe.Prober) *Monitor {
	if cfg.Tick <= 0 {
		cfg.Tick = time.Second
	}
	if cfg.DefaultWindow <= 0 {
		cfg.DefaultWindow = 30 * time.Second
	}
	if cfg.MaxSamples <= 0 {
		cfg.MaxSamples = 1000
	}
	if cfg.RecentCount <= 0 {
		cfg.RecentCount = 10
	}
	if cfg.FailThreshold <= 0 {
		cfg.FailThreshold = 2
	}
	if cfg.OKThreshold <= 0 {
		cfg.OKThreshold = 3
	}
	if cfg.TTFTBudgetMS <= 0 {
		cfg.TTFTBudgetMS = 600
	}
	m := &Monitor{cfg: cfg, prober: prober, status: StatusUnknown}
	if prober != nil {
		m.probeFunc = prober.Probe
	}
	return m
}

// SetProbeFunc 注入自定义探测函数（测试用）。
func (m *Monitor) SetProbeFunc(fn func(context.Context, int64) probe.Sample) {
	m.probeFunc = fn
}

// Run 启动持续评估循环：启动后立即探测一次，之后按 Tick 周期执行。
func (m *Monitor) Run(ctx context.Context) {
	m.Evaluate(ctx)
	ticker := time.NewTicker(m.cfg.Tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.Evaluate(ctx)
		}
	}
}

// EvaluateNow 立即执行一次评估（健康页“立即探测”按钮调用）。
func (m *Monitor) EvaluateNow(ctx context.Context) probe.Sample {
	return m.Evaluate(ctx)
}

// Evaluate 执行单次探测并更新全部状态。
func (m *Monitor) Evaluate(ctx context.Context) probe.Sample {
	m.evalMu.Lock()
	defer m.evalMu.Unlock()
	seq := m.seq.Add(1)
	var sample probe.Sample
	if m.probeFunc != nil {
		sample = m.probeFunc(ctx, seq)
	} else {
		sample = probe.Sample{Seq: seq, Time: time.Now(), Kind: probe.KindNetworkError, Detail: "未配置探测器"}
	}
	m.observe(sample)
	if m.cfg.OnTick != nil {
		m.cfg.OnTick(m.Snapshot())
	}
	return sample
}

func (m *Monitor) observe(sample probe.Sample) {
	m.mu.Lock()
	if m.startedAt.IsZero() {
		m.startedAt = sample.Time
	}
	m.samples = append(m.samples, sample)
	if len(m.samples) > m.cfg.MaxSamples {
		m.samples = m.samples[len(m.samples)-m.cfg.MaxSamples:]
	}
	last := sample
	m.lastSample = &last

	var recovery *RecoveryInfo
	if sample.Kind == probe.KindOK {
		if m.failStreak > 0 && m.incidentActive {
			rec := RecoveryInfo{
				StartedAt:       m.incidentStart,
				RecoveredAt:     sample.Time,
				RecoverySeconds: sample.Time.Sub(m.incidentStart).Seconds(),
				FailedSamples:   m.failStreak,
				FirstFailureSeq: m.incidentFirstSeq,
				FirstSuccessSeq: sample.Seq,
			}
			recovery = &rec
			recCopy := rec
			m.lastRecovery = &recCopy
		}
		m.failStreak = 0
		m.incidentActive = false
		m.okStreak++
	} else {
		if m.failStreak == 0 {
			m.streakStart = sample.Time
			m.incidentFirstSeq = sample.Seq
		}
		m.failStreak++
		m.okStreak = 0
		if !m.incidentActive && m.failStreak >= m.cfg.FailThreshold {
			m.incidentActive = true
			m.incidentStart = m.streakStart
		}
	}

	m.health = m.computeHealthLocked()
	m.status = m.deriveStatusLocked()
	recentMetrics := m.metricsLocked(m.cfg.RecentCount, 0, "recent")
	point := curve.Point{
		Seq:               sample.Seq,
		Time:              sample.Time.UTC(),
		Health:            round4(m.health),
		SuccessRate:       round4(recentMetrics.SuccessRate),
		TTFTp50MS:         round2(recentMetrics.TTFTP50MS),
		TTFTp95MS:         round2(recentMetrics.TTFTP95MS),
		WindowSamples:     recentMetrics.Samples,
		WindowRateLimited: recentMetrics.RateLimited,
		WindowStructural:  recentMetrics.StructuralError,
	}
	if m.cfg.PhaseFunc != nil {
		point.Phase = m.cfg.PhaseFunc()
	} else {
		point.Phase = string(m.status)
	}
	if m.cfg.TrafficPercentFunc != nil {
		point.TrafficPercent = m.cfg.TrafficPercentFunc()
	}
	if recovery != nil {
		secs := recovery.RecoverySeconds
		point.RecoverySeconds = &secs
	}
	m.mu.Unlock()

	if m.cfg.Curve != nil {
		_ = m.cfg.Curve.AppendPoint(point)
	}
	if recovery != nil && m.cfg.Curve != nil {
		_ = m.cfg.Curve.AddEvent(curve.Event{
			ID:              "recovery-" + strconv.FormatInt(recovery.FirstSuccessSeq, 10),
			StartedAt:       recovery.StartedAt.UTC(),
			RecoveredAt:     recovery.RecoveredAt.UTC(),
			RecoverySeconds: round2(recovery.RecoverySeconds),
			FailedSamples:   recovery.FailedSamples,
			FirstFailureSeq: recovery.FirstFailureSeq,
			FirstSuccessSeq: recovery.FirstSuccessSeq,
		})
	}
	if recovery != nil && m.cfg.OnRecovery != nil {
		m.cfg.OnRecovery(*recovery)
	}
}

func (m *Monitor) deriveStatusLocked() Status {
	if len(m.samples) == 0 {
		return StatusUnknown
	}
	if m.incidentActive {
		return StatusUnhealthy
	}
	if m.failStreak > 0 {
		return StatusDegraded
	}
	if m.okStreak >= m.cfg.OKThreshold {
		return StatusHealthy
	}
	return StatusDegraded
}

func (m *Monitor) computeHealthLocked() float64 {
	recent := m.tailLocked(m.cfg.RecentCount)
	if len(recent) == 0 {
		return 0
	}
	var ok, rateLimited, structural int
	var ttfts []float64
	for _, s := range recent {
		switch s.Kind {
		case probe.KindOK:
			ok++
			if s.TTFTMS > 0 {
				ttfts = append(ttfts, s.TTFTMS)
			}
		case probe.KindRateLimited:
			rateLimited++
		case probe.KindStructural:
			structural++
		}
	}
	n := float64(len(recent))
	successRate := float64(ok) / n
	latencyScore := 1.0
	if len(ttfts) > 0 {
		sort.Float64s(ttfts)
		p95 := percentileSorted(ttfts, 95)
		latencyScore = clamp01(1 - p95/m.cfg.TTFTBudgetMS)
	} else if ok == 0 {
		// 窗口内没有任何成功样本时，延迟维度没有可得分依据，记 0。
		latencyScore = 0
	}
	rlRate := float64(rateLimited) / n
	seRate := float64(structural) / n
	score := 0.7*successRate + 0.15*latencyScore +
		0.075*(1-rlRate) + 0.075*(1-seRate)
	return clamp01(score)
}

// Snapshot 返回当前状态与默认窗口/最近窗口指标。
func (m *Monitor) Snapshot() Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	snap := Snapshot{
		Status:         m.status,
		Health:         round4(m.health),
		GeneratedAt:    time.Now().UTC(),
		SampleCount:    len(m.samples),
		FailStreak:     m.failStreak,
		OKStreak:       m.okStreak,
		IncidentActive: m.incidentActive,
		Metrics:        m.metricsLocked(0, m.cfg.DefaultWindow, m.cfg.DefaultWindow.String()),
		Recent:         m.metricsLocked(m.cfg.RecentCount, 0, "recent"),
	}
	if m.incidentActive {
		t := m.incidentStart.UTC()
		snap.IncidentStartedAt = &t
	}
	if m.lastRecovery != nil {
		rec := *m.lastRecovery
		snap.LastRecovery = &rec
	}
	if m.lastSample != nil {
		s := *m.lastSample
		snap.LastSample = &s
	}
	return snap
}

// MetricsFor 计算指定时间窗口的指标；window<=0 表示全部样本。
func (m *Monitor) MetricsFor(window time.Duration, label string) Metrics {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.metricsLocked(0, window, label)
}

// QuerySamples 返回样本记录（最新在前），可按类型与时间窗口过滤。
func (m *Monitor) QuerySamples(limit int, kind probe.Kind, window time.Duration) []probe.Sample {
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := time.Now()
	out := make([]probe.Sample, 0, limit)
	for i := len(m.samples) - 1; i >= 0; i-- {
		s := m.samples[i]
		if window > 0 && now.Sub(s.Time) > window {
			continue
		}
		if kind != "" && s.Kind != kind {
			continue
		}
		out = append(out, s)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// KindCounts 返回全量样本的分类计数（审计核对用）。
func (m *Monitor) KindCounts() map[probe.Kind]int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	counts := make(map[probe.Kind]int)
	for _, s := range m.samples {
		counts[s.Kind]++
	}
	return counts
}

func (m *Monitor) tailLocked(n int) []probe.Sample {
	if n <= 0 || n > len(m.samples) {
		return m.samples
	}
	return m.samples[len(m.samples)-n:]
}

// metricsLocked 支持两种取窗方式：count>0 取最近 count 条；
// window>0 取最近 window 时长内的样本；都为 0 取默认全量环。
func (m *Monitor) metricsLocked(count int, window time.Duration, label string) Metrics {
	var subset []probe.Sample
	switch {
	case count > 0:
		subset = m.tailLocked(count)
	case window > 0:
		cutoff := time.Now().Add(-window)
		for _, s := range m.samples {
			if !s.Time.Before(cutoff) {
				subset = append(subset, s)
			}
		}
	default:
		subset = m.samples
	}
	mt := Metrics{Window: label, WindowStart: time.Now().UTC()}
	if len(subset) == 0 {
		return mt
	}
	mt.Samples = len(subset)
	var ttfts, latencies []float64
	var latencySum float64
	var earliest, latest time.Time
	for _, s := range subset {
		if earliest.IsZero() || s.Time.Before(earliest) {
			earliest = s.Time
		}
		if latest.IsZero() || s.Time.After(latest) {
			latest = s.Time
		}
		latencies = append(latencies, s.LatencyMS)
		latencySum += s.LatencyMS
		switch s.Kind {
		case probe.KindOK:
			mt.Success++
			if s.TTFTMS > 0 {
				ttfts = append(ttfts, s.TTFTMS)
			}
		case probe.KindRateLimited:
			mt.RateLimited++
		case probe.KindStructural:
			mt.StructuralError++
		case probe.KindHTTPError:
			mt.HTTPError++
		case probe.KindTimeout:
			mt.Timeout++
		case probe.KindNetworkError:
			mt.NetworkError++
		}
	}
	mt.WindowStart = earliest.UTC()
	n := float64(mt.Samples)
	mt.SuccessRate = ratio(mt.Success, n)
	mt.RateLimitRate = ratio(mt.RateLimited, n)
	mt.StructuralRate = ratio(mt.StructuralError, n)
	mt.LatencyAvgMS = round2(latencySum / n)
	sort.Float64s(latencies)
	mt.LatencyP95MS = round2(percentileSorted(latencies, 95))
	if len(ttfts) > 0 {
		sort.Float64s(ttfts)
		var ttftSum float64
		for _, v := range ttfts {
			ttftSum += v
		}
		mt.TTFTAvgMS = round2(ttftSum / float64(len(ttfts)))
		mt.TTFTP50MS = round2(percentileSorted(ttfts, 50))
		mt.TTFTP95MS = round2(percentileSorted(ttfts, 95))
		mt.TTFTMaxMS = round2(ttfts[len(ttfts)-1])
	}
	return mt
}

func ratio(part int, total float64) float64 {
	if total == 0 {
		return 0
	}
	return round4(float64(part) / total)
}

func percentileSorted(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	idx := int(math.Ceil(p/100*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
