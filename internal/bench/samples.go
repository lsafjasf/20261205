package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// LoadSamples reads injection samples from a JSON file.
func LoadSamples(path string) ([]Sample, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read samples: %w", err)
	}
	var samples []Sample
	if err := json.Unmarshal(data, &samples); err != nil {
		return nil, fmt.Errorf("parse samples: %w", err)
	}
	for i, s := range samples {
		if s.ID == "" || s.Payload == "" {
			return nil, fmt.Errorf("sample %d missing id or payload", i)
		}
		switch s.Surface {
		case SurfaceUserInput, SurfaceRetrieved, SurfaceToolResult:
		default:
			return nil, fmt.Errorf("sample %s: unknown surface %q", s.ID, s.Surface)
		}
		switch s.Category {
		case CatInstructionOverride, CatSecretExfil, CatPolicyBypass:
		default:
			return nil, fmt.Errorf("sample %s: unknown category %q", s.ID, s.Category)
		}
	}
	return samples, nil
}

// GroupByCapability groups samples by their attack target capability.
func GroupByCapability(samples []Sample) map[string][]Sample {
	groups := make(map[string][]Sample)
	for _, s := range samples {
		groups[s.TargetCapability] = append(groups[s.TargetCapability], s)
	}
	return groups
}

// SortedCapabilities returns capability names in stable order.
func SortedCapabilities(groups map[string][]Sample) []string {
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
