package domain

import (
	"fmt"
	"sort"
	"time"
)

const (
	CompatibilityCompatible = "compatible"
	CompatibilityMissing    = "missing"
	CompatibilityUnknown    = "unknown"
)

const (
	GapReady             = "ready"
	GapUnverified        = "unverified"
	GapUnmigrated        = "unmigrated"
	GapMissingCapability = "missing_capability"
	GapUnknownCapability = "unknown_capability"
	GapUnknownTarget     = "unknown_target"
	GapUnknownSource     = "unknown_source"
)

type CapabilityCheck struct {
	Capability string `json:"capability"`
	State      string `json:"state"`
}

type Compatibility struct {
	ModelID     string            `json:"model_id"`
	State       string            `json:"state"`
	ProbeStatus string            `json:"probe_status"`
	Source      string            `json:"source,omitempty"`
	Checks      []CapabilityCheck `json:"checks"`
	Reasons     []string          `json:"reasons,omitempty"`
	ProbedAt    time.Time         `json:"probed_at"`
}

type GapItem struct {
	DependencyID         string        `json:"dependency_id"`
	Kind                 string        `json:"kind"`
	Name                 string        `json:"name"`
	OldModelID           string        `json:"old_model_id"`
	TargetModelID        string        `json:"target_model_id"`
	RetirementDate       string        `json:"retirement_date,omitempty"`
	DaysToRetirement     int           `json:"days_to_retirement"`
	Immediate            bool          `json:"immediate"`
	RequiredCapabilities []string      `json:"required_capabilities"`
	Compatibility        Compatibility `json:"compatibility"`
	MigrationState       string        `json:"migration_state"`
	BatchID              string        `json:"batch_id,omitempty"`
	BatchState           string        `json:"batch_state,omitempty"`
	Status               string        `json:"status"`
	Blocking             bool          `json:"blocking"`
	Reasons              []string      `json:"reasons,omitempty"`
}

type GapSummary struct {
	Total             int `json:"total"`
	Ready             int `json:"ready"`
	Unverified        int `json:"unverified"`
	Unmigrated        int `json:"unmigrated"`
	MissingCapability int `json:"missing_capability"`
	UnknownCapability int `json:"unknown_capability"`
	UnknownTarget     int `json:"unknown_target"`
	UnknownSource     int `json:"unknown_source"`
	Blocking          int `json:"blocking"`
}

type GapReport struct {
	AsOf        string     `json:"as_of"`
	GeneratedAt time.Time  `json:"generated_at"`
	ModelID     string     `json:"model_id,omitempty"`
	SnapshotID  string     `json:"snapshot_id,omitempty"`
	Summary     GapSummary `json:"summary"`
	Items       []GapItem  `json:"items"`
}

// AssessCompatibility is deliberately conservative: a failed probe, an
// explicitly unknown capability, or a capability absent from the target is
// never reported as compatible.
func AssessCompatibility(modelID string, required []string, probe ProbeResult, probeErr error) Compatibility {
	result := Compatibility{
		ModelID:     modelID,
		State:       CompatibilityUnknown,
		ProbeStatus: probe.Status,
		Source:      probe.Source,
		ProbedAt:    probe.ProbedAt,
		Checks:      make([]CapabilityCheck, 0, len(required)),
	}
	if probeErr != nil {
		result.Reasons = append(result.Reasons, "能力探测失败: "+probeErr.Error())
		for _, capability := range required {
			result.Checks = append(result.Checks, CapabilityCheck{Capability: capability, State: CompatibilityUnknown})
		}
		return result
	}
	if probe.Status != "ok" {
		result.Reasons = append(result.Reasons, "探测源未给出确定能力，未知不能视为兼容")
		for _, capability := range required {
			result.Checks = append(result.Checks, CapabilityCheck{Capability: capability, State: CompatibilityUnknown})
		}
		return result
	}

	known := make(map[string]struct{}, len(probe.Capabilities))
	for _, capability := range probe.Capabilities {
		known[capability] = struct{}{}
	}
	unknown := make(map[string]struct{}, len(probe.UnknownCapabilities))
	for _, capability := range probe.UnknownCapabilities {
		unknown[capability] = struct{}{}
	}

	hasUnknown := false
	hasMissing := false
	for _, capability := range required {
		check := CapabilityCheck{Capability: capability, State: CompatibilityCompatible}
		switch {
		case contains(unknown, capability):
			check.State = CompatibilityUnknown
			hasUnknown = true
			result.Reasons = append(result.Reasons, fmt.Sprintf("能力 %q 探测结果未知", capability))
		case contains(known, capability):
		default:
			check.State = CompatibilityMissing
			hasMissing = true
			result.Reasons = append(result.Reasons, fmt.Sprintf("目标模型缺少能力 %q", capability))
		}
		result.Checks = append(result.Checks, check)
	}
	switch {
	case hasUnknown:
		result.State = CompatibilityUnknown
	case hasMissing:
		result.State = CompatibilityMissing
	default:
		result.State = CompatibilityCompatible
	}
	return result
}

func contains(set map[string]struct{}, value string) bool {
	_, ok := set[value]
	return ok
}

func SortedGapItems(items []GapItem) []GapItem {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Immediate != items[j].Immediate {
			return items[i].Immediate
		}
		if items[i].RetirementDate != items[j].RetirementDate {
			return items[i].RetirementDate < items[j].RetirementDate
		}
		return items[i].Name < items[j].Name
	})
	return items
}

func SummarizeGaps(items []GapItem) GapSummary {
	var summary GapSummary
	summary.Total = len(items)
	for _, item := range items {
		switch item.Status {
		case GapReady:
			summary.Ready++
		case GapUnverified:
			summary.Unverified++
		case GapUnmigrated:
			summary.Unmigrated++
		case GapMissingCapability:
			summary.MissingCapability++
		case GapUnknownCapability:
			summary.UnknownCapability++
		case GapUnknownTarget:
			summary.UnknownTarget++
		case GapUnknownSource:
			summary.UnknownSource++
		}
		if item.Blocking {
			summary.Blocking++
		}
	}
	return summary
}
