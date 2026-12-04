// Package mockplan simulates an unfinished model plan on the local device.
// The plan never crosses the sync boundary: only messages, attachment
// references, model version and tool steps are uploaded by the backend.
package mockplan

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// StepState is the local execution state of one plan step.
type StepState string

const (
	StatePending   StepState = "pending"
	StateRunning   StepState = "running"
	StateCompleted StepState = "completed"
	StateFailed    StepState = "failed"
)

// PlanStep is a single entry in the locally mocked model plan.
type PlanStep struct {
	ID          string    `json:"id"`
	Description string    `json:"description"`
	State       StepState `json:"state"`
	Attempts    int       `json:"attempts"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Plan is the unfinished model plan attached to a session on one device.
type Plan struct {
	SessionID string     `json:"sessionId"`
	DeviceID  string     `json:"deviceId"`
	Steps     []PlanStep `json:"steps"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type planFile struct {
	Plans map[string]*Plan `json:"plans"`
}

// Planner stores unfinished plans in a local-only JSON file.
type Planner struct {
	mu   sync.Mutex
	path string
	data *planFile
}

// NewPlanner opens (or creates) the local mock plan store at dir/plans.json.
func NewPlanner(dir string) (*Planner, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("mockplan: create dir: %w", err)
	}
	p := &Planner{
		path: filepath.Join(dir, "plans.json"),
		data: &planFile{Plans: map[string]*Plan{}},
	}
	raw, err := os.ReadFile(p.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("mockplan: read: %w", err)
	default:
		if err := json.Unmarshal(raw, p.data); err != nil {
			return nil, fmt.Errorf("mockplan: parse: %w", err)
		}
	}
	return p, nil
}

func (p *Planner) persistLocked() error {
	raw, err := json.MarshalIndent(p.data, "", "  ")
	if err != nil {
		return fmt.Errorf("mockplan: marshal: %w", err)
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("mockplan: write: %w", err)
	}
	if err := os.Rename(tmp, p.path); err != nil {
		return fmt.Errorf("mockplan: rename: %w", err)
	}
	return nil
}

func planKey(deviceID, sessionID string) string {
	return deviceID + "/" + sessionID
}

// UpsertPlan creates or replaces the local unfinished plan for a session.
func (p *Planner) UpsertPlan(plan *Plan) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	plan.UpdatedAt = time.Now().UTC()
	for i := range plan.Steps {
		if plan.Steps[i].State == "" {
			plan.Steps[i].State = StatePending
		}
		if plan.Steps[i].UpdatedAt.IsZero() {
			plan.Steps[i].UpdatedAt = plan.UpdatedAt
		}
	}
	key := planKey(plan.DeviceID, plan.SessionID)
	p.data.Plans[key] = clonePlan(plan)
	return p.persistLocked()
}

// GetPlan returns the local plan for a session, or nil when none exists.
func (p *Planner) GetPlan(deviceID, sessionID string) (*Plan, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	plan, ok := p.data.Plans[planKey(deviceID, sessionID)]
	if !ok {
		return nil, nil
	}
	return clonePlan(plan), nil
}

// AdvanceStep moves one plan step to a new state and records an attempt.
func (p *Planner) AdvanceStep(deviceID, sessionID, stepID string, state StepState) (*Plan, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	plan, ok := p.data.Plans[planKey(deviceID, sessionID)]
	if !ok {
		return nil, fmt.Errorf("mockplan: no plan for %s", sessionID)
	}
	for i := range plan.Steps {
		if plan.Steps[i].ID != stepID {
			continue
		}
		plan.Steps[i].State = state
		plan.Steps[i].Attempts++
		plan.Steps[i].UpdatedAt = time.Now().UTC()
		plan.UpdatedAt = plan.Steps[i].UpdatedAt
		if err := p.persistLocked(); err != nil {
			return nil, err
		}
		return clonePlan(plan), nil
	}
	return nil, fmt.Errorf("mockplan: step %s not found", stepID)
}

// PendingSteps returns the steps that still need work when the session is
// restored on this device.
func (p *Planner) PendingSteps(deviceID, sessionID string) ([]PlanStep, error) {
	plan, err := p.GetPlan(deviceID, sessionID)
	if err != nil || plan == nil {
		return nil, err
	}
	var pending []PlanStep
	for _, step := range plan.Steps {
		if step.State == StatePending || step.State == StateRunning || step.State == StateFailed {
			pending = append(pending, step)
		}
	}
	sort.SliceStable(pending, func(i, j int) bool { return pending[i].ID < pending[j].ID })
	return pending, nil
}

func clonePlan(plan *Plan) *Plan {
	raw, _ := json.Marshal(plan)
	var out Plan
	_ = json.Unmarshal(raw, &out)
	return &out
}
