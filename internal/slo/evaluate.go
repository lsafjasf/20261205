package slo

import "time"

const (
	ActionDegraded   = "auto_degrade"
	ActionSuppressed = "suppressed_insufficient_samples"
	ActionCooldown   = "cooldown_skip"
	ActionHealthy    = "none"
)

// Evaluate checks one bucket against its threshold. Insufficient samples never
// trigger auto-degradation; instead a suppression record is archived.
func (c *Collector) Evaluate(key string, now time.Time) (Evaluation, *DegradationRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.evaluateLocked(key, now)
}

func (c *Collector) evaluateLocked(key string, now time.Time) (Evaluation, *DegradationRecord) {
	threshold, ok := c.thresholds[key]
	if !ok {
		return Evaluation{}, nil
	}
	nowMs := now.UnixMilli()
	samples := c.windows[key].Active(nowMs)

	evaluation := Evaluation{
		FeatureType:   threshold.FeatureType,
		ContextBucket: threshold.ContextBucket,
		SampleCount:   len(samples),
		MinSamples:    c.protection.MinSamples,
		TotalTargetMs: threshold.TotalP95Ms,
		Stages:        make([]StageObservation, 0, len(threshold.Stages)),
	}

	if len(samples) < c.protection.MinSamples {
		record := c.appendRecordLocked(now, threshold, evaluation, ActionSuppressed,
			"insufficient samples: auto-degradation is not permitted")
		return evaluation, record
	}
	evaluation.Sufficient = true

	totals := make([]int64, len(samples))
	for i, sample := range samples {
		totals[i] = sample.TotalMs()
	}
	evaluation.TotalObservedMs, _ = PercentileMs(totals, Percentile)
	evaluation.TotalBreach = evaluation.TotalObservedMs > threshold.TotalP95Ms

	for _, stageTarget := range threshold.Stages {
		values := make([]int64, len(samples))
		for i, sample := range samples {
			values[i], _ = sample.StageMs(stageTarget.Stage)
		}
		observed, _ := PercentileMs(values, Percentile)
		breach := observed > stageTarget.TargetP95Ms
		evaluation.Stages = append(evaluation.Stages, StageObservation{
			Stage:      stageTarget.Stage,
			ObservedMs: observed,
			TargetMs:   stageTarget.TargetP95Ms,
			Breach:     breach,
		})
		if breach {
			evaluation.BreachedStages = append(evaluation.BreachedStages, stageTarget.Stage)
		}
	}

	if !evaluation.AnyBreach() {
		return evaluation, nil
	}

	if !c.protection.AutoDegradeEnabled {
		return evaluation, nil
	}
	if last, ok := c.cooldown[key]; ok && now.Sub(last) < time.Duration(c.protection.CooldownSeconds)*time.Second {
		record := c.appendRecordLocked(now, threshold, evaluation, ActionCooldown,
			"breach observed but bucket is in cooldown")
		return evaluation, record
	}

	c.cooldown[key] = now
	record := c.appendRecordLocked(now, threshold, evaluation, ActionDegraded,
		"p95 latency exceeded SLO threshold")
	return evaluation, record
}

func (c *Collector) EvaluateAll(now time.Time) []DegradationRecord {
	records := make([]DegradationRecord, 0)
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.thresholds {
		if _, record := c.evaluateLocked(key, now); record != nil {
			records = append(records, *record)
		}
	}
	return records
}

func (c *Collector) appendRecordLocked(now time.Time, t Threshold, e Evaluation, action, reason string) *DegradationRecord {
	record := DegradationRecord{
		ID:             c.nextID,
		At:             now.UTC().Format(time.RFC3339),
		FeatureType:    t.FeatureType,
		ContextBucket:  t.ContextBucket,
		Action:         action,
		Degraded:       action == ActionDegraded,
		Reason:         reason,
		SampleCount:    e.SampleCount,
		MinSamples:     c.protection.MinSamples,
		BreachedStages: append([]string(nil), e.BreachedStages...),
		TotalBreach:    e.TotalBreach,
		ObservedP95Ms:  e.TotalObservedMs,
		TargetP95Ms:    t.TotalP95Ms,
	}
	c.nextID++
	c.records = append(c.records, record)
	return &record
}
