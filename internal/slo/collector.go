package slo

import (
	"fmt"
	"sync"
	"time"
)

type DegradationRecord struct {
	ID             int64    `json:"id"`
	At             string   `json:"at"`
	FeatureType    string   `json:"featureType"`
	ContextBucket  string   `json:"contextBucket"`
	Action         string   `json:"action"`
	Degraded       bool     `json:"degraded"`
	Reason         string   `json:"reason"`
	SampleCount    int      `json:"sampleCount"`
	MinSamples     int      `json:"minSamples"`
	BreachedStages []string `json:"breachedStages"`
	TotalBreach    bool     `json:"totalBreach"`
	ObservedP95Ms  int64    `json:"observedTotalP95Ms"`
	TargetP95Ms    int64    `json:"targetTotalP95Ms"`
}

type Collector struct {
	mu         sync.Mutex
	protection Protection
	windows    map[string]*Window
	thresholds map[string]Threshold
	cooldown   map[string]time.Time
	records    []DegradationRecord
	nextID     int64
}

func NewCollector(protection Protection, thresholds []Threshold) *Collector {
	c := &Collector{
		protection: protection,
		windows:    make(map[string]*Window),
		thresholds: make(map[string]Threshold, len(thresholds)),
		cooldown:   make(map[string]time.Time),
		nextID:     1,
	}
	for _, t := range thresholds {
		c.thresholds[t.Key()] = t
		c.windows[t.Key()] = NewWindow(protection.WindowSampleLimit, protection.WindowDurationSeconds)
	}
	return c
}

func (c *Collector) Record(s Sample) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	key := BucketKey(s.FeatureType, s.ContextBucket)
	window, ok := c.windows[key]
	if !ok {
		return fmt.Errorf("unknown bucket %q", key)
	}
	if s.ID <= 0 {
		s.ID = c.nextID
		c.nextID++
	} else if s.ID >= c.nextID {
		c.nextID = s.ID + 1
	}
	window.Add(s)
	return nil
}

func (c *Collector) Snapshot(nowMs int64) map[string][]Sample {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := make(map[string][]Sample, len(c.windows))
	for key, window := range c.windows {
		out[key] = window.Active(nowMs)
	}
	return out
}

func (c *Collector) Records() []DegradationRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]DegradationRecord(nil), c.records...)
}
