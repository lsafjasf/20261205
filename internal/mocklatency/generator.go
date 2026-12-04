package mocklatency

import (
	"math/rand/v2"
	"sloagent/internal/slo"
	"sync"
	"time"
)

// Generator produces synthetic queue/inference/stream latency samples locally.
// No external model endpoint is called.
type Generator struct {
	mu         sync.Mutex
	rng        *rand.Rand
	stageOrder []string
}

func New(seed uint64) *Generator {
	return &Generator{
		rng:        rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)),
		stageOrder: []string{slo.StageQueue, slo.StageInference, slo.StageStream},
	}
}

func NewTimeSeeded() *Generator {
	return New(uint64(time.Now().UnixNano()))
}

// Healthy builds a sample whose per-stage and total latency stay below target.
func (g *Generator) Healthy(t slo.Threshold, id int64, at time.Time) slo.Sample {
	values := make(map[string]int64, 3)
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, stage := range g.stageOrder {
		target, _ := t.StageTarget(stage)
		factor := 0.45 + g.rng.Float64()*0.3
		values[stage] = clampMs(int64(float64(target)*factor), 1)
	}
	return buildSample(id, t, at, values)
}

// Breach builds a sample that pushes the bucket p95 past the SLO. The stage
// multipliers inflate every stage; the total breach is guaranteed by the sum.
func (g *Generator) Breach(t slo.Threshold, id int64, at time.Time) slo.Sample {
	multipliers := map[string]float64{
		slo.StageQueue:     1.55,
		slo.StageInference: 1.7,
		slo.StageStream:    1.6,
	}
	values := make(map[string]int64, 3)
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, stage := range g.stageOrder {
		target, _ := t.StageTarget(stage)
		jitter := 1 + (g.rng.Float64()-0.5)*0.1
		values[stage] = clampMs(int64(float64(target)*multipliers[stage]*jitter), 1)
	}
	return buildSample(id, t, at, values)
}

func buildSample(id int64, t slo.Threshold, at time.Time, values map[string]int64) slo.Sample {
	return slo.Sample{
		ID:            id,
		FeatureType:   t.FeatureType,
		ContextBucket: t.ContextBucket,
		AtUnixMs:      at.UnixMilli(),
		QueueMs:       values[slo.StageQueue],
		InferenceMs:   values[slo.StageInference],
		StreamMs:      values[slo.StageStream],
	}
}

func clampMs(v, min int64) int64 {
	if v < min {
		return min
	}
	return v
}
