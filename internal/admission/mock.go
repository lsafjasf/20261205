package admission

import (
	"encoding/json"
	"fmt"
	"os"
)

// MockCompatSource loads interface-compatibility samples from a local
// JSON file, standing in for the real compatibility probe service.
type MockCompatSource struct {
	reports map[string]CompatReport
}

func NewMockCompatSource(path string) (*MockCompatSource, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load compat mock: %w", err)
	}
	var reports map[string]CompatReport
	if err := json.Unmarshal(data, &reports); err != nil {
		return nil, fmt.Errorf("parse compat mock: %w", err)
	}
	return &MockCompatSource{reports: reports}, nil
}

func (m *MockCompatSource) CompatReport(supplierID string) (*CompatReport, error) {
	r, ok := m.reports[supplierID]
	if !ok {
		return nil, fmt.Errorf("no compat sample for supplier %s", supplierID)
	}
	return &r, nil
}
