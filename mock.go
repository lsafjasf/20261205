package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// DataLevel ranks how sensitive the data a capability may touch is.
// Ordered from least to most sensitive.
var dataLevelRank = map[string]int{
	"public":       0,
	"internal":     1,
	"confidential": 2,
	"secret":       3,
}

// Capability describes one AI feature in the catalog.
type Capability struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	MinDataLevel string   `json:"minDataLevel"`
	ImpactScope  []string `json:"impactScope"`
	ExpiryPolicy string   `json:"expiryPolicy"`
}

// RoleGrant is the mock baseline: which capabilities a tenant+role
// already has, and up to which data level.
type RoleGrant struct {
	CapabilityID string `json:"capabilityId"`
	MaxDataLevel string `json:"maxDataLevel"`
}

// MockData is loaded from the local mock file and never mutated at runtime.
type MockData struct {
	Capabilities []Capability              `json:"capabilities"`
	Baseline     map[string]map[string][]RoleGrant `json:"baseline"` // tenant -> role -> grants
}

func LoadMock(path string) (*MockData, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read mock: %w", err)
	}
	var m MockData
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse mock: %w", err)
	}
	for _, c := range m.Capabilities {
		if _, ok := dataLevelRank[c.MinDataLevel]; !ok {
			return nil, fmt.Errorf("capability %s: unknown data level %q", c.ID, c.MinDataLevel)
		}
	}
	return &m, nil
}

func (m *MockData) capability(id string) *Capability {
	for i := range m.Capabilities {
		if m.Capabilities[i].ID == id {
			return &m.Capabilities[i]
		}
	}
	return nil
}

// EffectiveFor lists the capabilities available to a tenant/role at a data
// level: mock baseline grants plus currently approved (non-revoked,
// non-expired) extension grants are resolved by the server, not here.
func (m *MockData) baselineFor(tenant, role string) []RoleGrant {
	if roles, ok := m.Baseline[tenant]; ok {
		if grants, ok := roles[role]; ok {
			return grants
		}
	}
	return nil
}
