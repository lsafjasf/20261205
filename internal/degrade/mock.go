package degrade

import (
	"math"
	"sync"
	"time"
)

type MockMode string

const (
	MockSteady  MockMode = "steady"
	MockDegrade MockMode = "degrade"
	MockRecover MockMode = "recover"
	MockDrill   MockMode = "drill"
	MockPaused  MockMode = "paused"
)

type CurvePoint struct {
	At              time.Time `json:"at"`
	Severity        float64   `json:"severity"`
	HealthScore     float64   `json:"healthScore"`
	AvailabilityPct float64   `json:"availabilityPct"`
	TargetLevel     Level     `json:"targetLevel"`
}

type MockView struct {
	Mode        MockMode     `json:"mode"`
	Label       string       `json:"label"`
	Severity    float64      `json:"severity"`
	TargetLevel Level        `json:"targetLevel"`
	Curve       []CurvePoint `json:"curve"`
	UpdatedAt   time.Time    `json:"updatedAt"`
}

type Mock struct {
	mu        sync.Mutex
	mode      MockMode
	severity  float64
	turning   bool
	peakSince time.Time
	ticks     int
	updatedAt time.Time
	curve     []CurvePoint
}

func NewMock(now time.Time) *Mock {
	return &Mock{
		mode:      MockSteady,
		updatedAt: now,
		curve:     make([]CurvePoint, 0, 120),
	}
}

func (m *Mock) StartDegrade(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = MockDegrade
	m.turning = false
	m.updatedAt = now
}

func (m *Mock) StartRecover(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = MockRecover
	m.turning = false
	m.updatedAt = now
}

func (m *Mock) StartDrill(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = MockDrill
	m.severity = 0
	m.turning = false
	m.peakSince = time.Time{}
	m.updatedAt = now
	m.curve = m.curve[:0]
}

func (m *Mock) Pause(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = MockPaused
	m.updatedAt = now
}

func (m *Mock) Reset(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = MockSteady
	m.severity = 0
	m.turning = false
	m.peakSince = time.Time{}
	m.updatedAt = now
	m.curve = m.curve[:0]
}

// Step advances one deterministic mock sample. The curve is intentionally
// local and reproducible: no external network calls are made.
func (m *Mock) Step(now time.Time) Observation {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ticks++
	m.advanceLocked(now)
	obs := observationFor(m.severity, now, m.ticks)
	m.updatedAt = now
	m.curve = append(m.curve, CurvePoint{
		At:              now,
		Severity:        round1(m.severity),
		HealthScore:     obs.HealthScore(),
		AvailabilityPct: obs.AvailabilityPct,
		TargetLevel:     TargetLevel(obs),
	})
	if len(m.curve) > 120 {
		m.curve = m.curve[len(m.curve)-120:]
	}
	return obs
}

func (m *Mock) advanceLocked(now time.Time) {
	switch m.mode {
	case MockDegrade:
		m.severity = math.Min(5, m.severity+0.4)
	case MockRecover:
		m.severity = math.Max(0, m.severity-0.35)
		if m.severity == 0 {
			m.mode = MockSteady
		}
	case MockDrill:
		if !m.turning {
			m.severity = math.Min(5, m.severity+0.4)
			if m.severity == 5 {
				m.turning = true
				m.peakSince = now
			}
			return
		}
		// Hold the peak long enough for the engine to walk the remaining
		// adjacent rungs (including the final read-only level).
		if now.Sub(m.peakSince) < 22*time.Second {
			return
		}
		m.severity = math.Max(0, m.severity-0.35)
		if m.severity == 0 {
			m.mode = MockSteady
			m.turning = false
		}
	}
}

func (m *Mock) View() MockView {
	m.mu.Lock()
	defer m.mu.Unlock()
	curve := append([]CurvePoint(nil), m.curve...)
	obs := observationFor(m.severity, m.updatedAt, m.ticks)
	return MockView{
		Mode:        m.mode,
		Label:       modeLabel(m.mode),
		Severity:    round1(m.severity),
		TargetLevel: TargetLevel(obs),
		Curve:       curve,
		UpdatedAt:   m.updatedAt,
	}
}

func modeLabel(mode MockMode) string {
	switch mode {
	case MockDegrade:
		return "故障注入中"
	case MockRecover:
		return "恢复曲线运行中"
	case MockDrill:
		return "自动演练中"
	case MockPaused:
		return "已暂停采样"
	default:
		return "健康稳态"
	}
}

type metricBand struct {
	availability, toolError, toolLatency, modelError, contextUsage, generationError, queue float64
}

var bands = []metricBand{
	{99.8, 1.0, 420, 0.7, 42, 0.4, 4},
	{95.0, 33.0, 2300, 8.0, 55, 6.0, 9},
	{88.0, 41.0, 2550, 45.0, 64, 18.0, 14},
	{77.0, 49.0, 3100, 54.0, 93.0, 42.0, 22},
	{59.0, 60.0, 3600, 67.0, 89.0, 73.0, 36},
	{23.0, 79.0, 4600, 86.0, 92.0, 91.0, 50},
}

func observationFor(severity float64, now time.Time, tick int) Observation {
	severity = math.Max(0, math.Min(5, severity))
	low := int(math.Floor(severity))
	high := low + 1
	if high >= len(bands) {
		high = len(bands) - 1
	}
	frac := severity - float64(low)
	jitter := math.Sin(float64(tick)*1.73) * 0.35
	return Observation{
		At:                  now,
		AvailabilityPct:     round1(blend(bands[low].availability, bands[high].availability, frac) + jitter*0.5),
		ToolErrorRate:       round1(clampPct(blend(bands[low].toolError, bands[high].toolError, frac) + jitter)),
		ToolLatencyP95MS:    round1(blend(bands[low].toolLatency, bands[high].toolLatency, frac) + jitter*30),
		ModelErrorRate:      round1(clampPct(blend(bands[low].modelError, bands[high].modelError, frac) + jitter*0.8)),
		ContextUsagePct:     round1(clampPct(blend(bands[low].contextUsage, bands[high].contextUsage, frac) + jitter*0.4)),
		GenerationErrorRate: round1(clampPct(blend(bands[low].generationError, bands[high].generationError, frac) + jitter*0.7)),
		QueueDepth:          int(math.Round(blend(bands[low].queue, bands[high].queue, frac))),
	}
}

func blend(a, b, frac float64) float64 {
	return a + (b-a)*frac
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
