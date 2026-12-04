// Package mock produces local, deterministic telemetry samples used to
// exercise the capacity planner. No network access is involved.
package mock

import (
	"math"
	"math/rand/v2"
	"time"

	"capacityplanner/internal/domain"
)

// Config controls the generated synthetic history.
type Config struct {
	Start        time.Time
	Buckets      int // 时间桶数量
	Bucket       time.Duration
	Period       int // 季节周期（桶数），24 表示日内模式
	Seed         uint64
	AnomalyCount int // 注入的异常事件数
}

// InjectedAnomaly records a synthetic spike so tests can validate detection.
type InjectedAnomaly struct {
	Time   time.Time
	Metric domain.Metric
}

// Generate returns synthetic samples plus the anomalies that were injected.
func Generate(cfg Config) ([]domain.Sample, []InjectedAnomaly) {
	rng := rand.New(rand.NewPCG(cfg.Seed, cfg.Seed^0x9e3779b97f4a7c15))
	samples := make([]domain.Sample, cfg.Buckets)
	var injected []InjectedAnomaly

	const baseRequests = 1200.0
	const baseContext = 1800.0

	// 选择白天时段的桶注入异常，避免与季节性低谷混淆。
	anomalyAt := pickAnomalyBuckets(rng, cfg)

	for i := range cfg.Buckets {
		t := cfg.Start.Add(time.Duration(i) * cfg.Bucket)
		hour := t.Hour()
		phase := 2 * math.Pi * float64(hour-9) / float64(cfg.Period)
		seasonal := 0.25 + 0.75*(0.5+0.5*math.Sin(phase)) // 日内 [0.25,1]

		requests := baseRequests*seasonal + rng.NormFloat64()*45
		context := baseContext*(0.85+0.15*seasonal) + rng.NormFloat64()*110

		isAnomaly := anomalyAt[i]
		if isAnomaly {
			spike := 2.1 + rng.Float64()*1.1 // 2.1x ~ 3.2x
			requests *= spike
			injected = append(injected, InjectedAnomaly{Time: t, Metric: domain.MetricRequests})
			if rng.Float64() < 0.7 {
				context *= 1.4 + rng.Float64()*0.4
				injected = append(injected, InjectedAnomaly{Time: t, Metric: domain.MetricContext})
			}
		}

		// Little's law 风格换算：并发 ≈ 到达率(rps) × 平均处理时长(s)。
		perSecond := requests / cfg.Bucket.Seconds()
		avgDuration := 26 + context/220
		concurrency := perSecond*avgDuration + rng.NormFloat64()*0.6
		if isAnomaly {
			concurrency *= 1.8
			injected = append(injected, InjectedAnomaly{Time: t, Metric: domain.MetricConcur})
		}

		samples[i] = domain.Sample{
			Time:          t,
			Requests:      math.Max(0, requests),
			ContextTokens: math.Max(200, context),
			Concurrency:   math.Max(0, concurrency),
		}
	}
	return samples, injected
}

func pickAnomalyBuckets(rng *rand.Rand, cfg Config) map[int]bool {
	picked := make(map[int]bool)
	if cfg.AnomalyCount == 0 {
		return picked
	}
	// 候选桶限定在 8:00-22:00 的业务时段，避免与夜间季节低谷混淆。
	candidates := make([]int, 0, cfg.Buckets)
	for i := range cfg.Buckets {
		hour := cfg.Start.Add(time.Duration(i) * cfg.Bucket).Hour()
		if hour >= 8 && hour <= 22 {
			candidates = append(candidates, i)
		}
	}
	rng.Shuffle(len(candidates), func(a, b int) {
		candidates[a], candidates[b] = candidates[b], candidates[a]
	})
	count := min(len(candidates), cfg.AnomalyCount)
	for _, idx := range candidates[:count] {
		picked[idx] = true
	}
	return picked
}
