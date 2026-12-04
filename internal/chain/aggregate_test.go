package chain_test

import (
	"testing"

	"audit-export/internal/audit"
	"audit-export/internal/chain"
	"audit-export/internal/mask"
	"audit-export/internal/mockdata"
)

func aggregateSeed(t *testing.T) []audit.ChainSummary {
	t.Helper()
	m := mask.New(mask.DefaultPolicy())
	masked := m.MaskEvents(mockdata.SeedEvents())
	return chain.Aggregate(masked, mockdata.AnomalySamples())
}

func TestAggregateGroupsByCallChain(t *testing.T) {
	chains := aggregateSeed(t)
	if len(chains) != 4 {
		t.Fatalf("expected 4 seed chains, got %d", len(chains))
	}
	byID := make(map[string]audit.ChainSummary, len(chains))
	for _, c := range chains {
		byID[c.TraceID] = c
	}
	happy := byID["chain-req-1001"]
	if happy.EventCount != 5 {
		t.Fatalf("chain-1001 events = %d want 5", happy.EventCount)
	}
	if happy.Kinds[audit.KindModel] != 2 || happy.Kinds[audit.KindRetrieval] != 1 ||
		happy.Kinds[audit.KindTool] != 1 || happy.Kinds[audit.KindPermission] != 1 {
		t.Fatalf("chain-1001 kind counts wrong: %+v", happy.Kinds)
	}
	if happy.HasAnomaly {
		t.Fatalf("chain-1001 should be normal, signals=%v", happy.AnomalyKinds)
	}
}

func TestAnomalousChainCorrelationSignals(t *testing.T) {
	chains := aggregateSeed(t)
	var failure *audit.ChainSummary
	for i := range chains {
		if chains[i].TraceID == "chain-req-1002" {
			failure = &chains[i]
		}
	}
	if failure == nil {
		t.Fatal("chain-req-1002 missing")
	}
	want := map[string]bool{
		"permission_denied": false,
		"model_timeout":     false,
		"retrieval_empty":   false,
		"retrieval_slow":    false,
		"tool_failure":      false,
	}
	for _, sig := range failure.AnomalyKinds {
		if _, ok := want[sig]; ok {
			want[sig] = true
		}
	}
	for sig, found := range want {
		if !found {
			t.Errorf("chain-1002 missing anomaly signal %q (have %v)", sig, failure.AnomalyKinds)
		}
	}
	if len(failure.AnomalySamples) != 1 || failure.AnomalySamples[0].SampleID != "ANOM-001" {
		t.Fatalf("expected attached ANOM-001 sample, got %+v", failure.AnomalySamples)
	}
	// The shared api_key hash must correlate model/tool/permission events.
	var apiGroups []audit.CorrelationKey
	for _, g := range failure.Correlations {
		if g.Field == "api_key" {
			apiGroups = append(apiGroups, g)
		}
	}
	if len(apiGroups) != 1 {
		t.Fatalf("expected one api_key correlation group in chain-1002, got %d", len(apiGroups))
	}
	kinds := map[audit.Kind]bool{}
	for _, ref := range apiGroups[0].Occurrences {
		kinds[ref.Kind] = true
	}
	if !kinds[audit.KindModel] || !kinds[audit.KindTool] || !kinds[audit.KindPermission] {
		t.Fatalf("api_key correlation must span model/tool/permission, got %+v", kinds)
	}
}

func TestInjectionChainBlockedSignals(t *testing.T) {
	chains := aggregateSeed(t)
	var injection *audit.ChainSummary
	for i := range chains {
		if chains[i].TraceID == "chain-req-1004" {
			injection = &chains[i]
		}
	}
	if injection == nil || !injection.HasAnomaly {
		t.Fatal("chain-req-1004 should be anomalous")
	}
	signals := map[string]bool{}
	for _, s := range injection.AnomalyKinds {
		signals[s] = true
	}
	if !signals["prompt_injection"] || !signals["permission_denied"] || !signals["tool_blocked"] {
		t.Fatalf("injection chain signals incomplete: %v", injection.AnomalyKinds)
	}
}

func TestIncrementalChainAggregates(t *testing.T) {
	m := mask.New(mask.DefaultPolicy())
	masked := m.MaskEvents(mockdata.IncrementalChain())
	chains := chain.Aggregate(masked, mockdata.AnomalySamples())
	if len(chains) != 1 || chains[0].TraceID != "chain-req-1005" {
		t.Fatalf("incremental chain aggregation wrong: %+v", chains)
	}
	if !chains[0].HasAnomaly {
		t.Fatal("chain-1005 tool 503 should be anomalous")
	}
}
