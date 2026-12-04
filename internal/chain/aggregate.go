// Package chain aggregates masked audit events into call chains
// (TraceID), counts the four event kinds and statuses, detects anomaly
// signals and attaches local-mock correlation samples.
package chain

import (
	"sort"

	"audit-export/internal/audit"
	"audit-export/internal/mask"
)

// SlowRetrievalThresholdMS marks retrieval latency above which a
// retrieval event is flagged as a performance anomaly.
const SlowRetrievalThresholdMS = 800

// Aggregate groups masked events by TraceID into chain summaries.
// Samples are attached to the chain whose TraceID matches.
func Aggregate(events []mask.MaskedEvent, samples []audit.AnomalySample) []audit.ChainSummary {
	byTrace := make(map[string]*audit.ChainSummary)
	order := make([]string, 0)

	samplesByTrace := make(map[string][]audit.AnomalySample)
	for _, s := range samples {
		samplesByTrace[s.TraceID] = append(samplesByTrace[s.TraceID], s)
	}

	for _, ev := range events {
		chainSummary, ok := byTrace[ev.TraceID]
		if !ok {
			chainSummary = &audit.ChainSummary{
				TraceID:  ev.TraceID,
				Kinds:    make(map[audit.Kind]int),
				Statuses: make(map[string]int),
			}
			byTrace[ev.TraceID] = chainSummary
			order = append(order, ev.TraceID)
		}
		chainSummary.EventCount++
		chainSummary.Kinds[ev.Kind]++
		chainSummary.Statuses[ev.Status]++
		if chainSummary.StartTS.IsZero() || ev.Timestamp.Before(chainSummary.StartTS) {
			chainSummary.StartTS = ev.Timestamp
		}
		if ev.Timestamp.After(chainSummary.EndTS) {
			chainSummary.EndTS = ev.Timestamp
		}
		chainSummary.Events = append(chainSummary.Events, ev)
		chainSummary.AnomalyKinds = appendUnique(chainSummary.AnomalyKinds, anomalySignals(ev)...)
	}

	chains := make([]audit.ChainSummary, 0, len(order))
	for _, traceID := range order {
		chainSummary := byTrace[traceID]
		chainSummary.AnomalyKinds = uniqueSorted(chainSummary.AnomalyKinds)
		chainSummary.HasAnomaly = len(chainSummary.AnomalyKinds) > 0
		chainSummary.Correlations = mask.CorrelationsForChain(chainSummary.Events)
		if attached := samplesByTrace[traceID]; len(attached) > 0 {
			chainSummary.AnomalySamples = append([]audit.AnomalySample(nil), attached...)
		}
		chains = append(chains, *chainSummary)
	}
	return chains
}

func appendUnique(dst []string, values ...string) []string {
	for _, v := range values {
		if v == "" {
			continue
		}
		exists := false
		for _, existing := range dst {
			if existing == v {
				exists = true
				break
			}
		}
		if !exists {
			dst = append(dst, v)
		}
	}
	return dst
}

func uniqueSorted(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
