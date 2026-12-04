package httpapi

import (
	"time"

	"content.safety/simulator/internal/model"
)

type DiffResponse struct {
	RunID                 string             `json:"runId"`
	CreatedAt             time.Time          `json:"createdAt"`
	OldPolicy             model.PolicyRef    `json:"oldPolicy"`
	NewPolicy             model.PolicyRef    `json:"newPolicy"`
	Summary               model.Summary      `json:"summary"`
	NewlyBlocked          []model.DiffItem   `json:"newlyBlocked"`
	Unblocked             []model.DiffItem   `json:"unblocked"`
	ClassificationChanges []model.DiffItem   `json:"classificationChanges"`
	HighRisk              []model.DiffItem   `json:"highRisk"`
	Release               model.ReleaseState `json:"release"`
	SnapshotFile          string             `json:"snapshotFile"`
}

func buildDiffResponse(run *model.Snapshot) DiffResponse {
	response := DiffResponse{
		RunID:                 run.ID,
		CreatedAt:             run.CreatedAt,
		OldPolicy:             run.OldPolicy,
		NewPolicy:             run.NewPolicy,
		Summary:               run.Summary,
		NewlyBlocked:          make([]model.DiffItem, 0),
		Unblocked:             make([]model.DiffItem, 0),
		ClassificationChanges: make([]model.DiffItem, 0),
		HighRisk:              make([]model.DiffItem, 0),
		Release:               run.Release,
		SnapshotFile:          run.SnapshotFile,
	}
	for _, change := range run.Changes {
		if change.NewlyBlocked {
			response.NewlyBlocked = append(response.NewlyBlocked, change)
		}
		if change.Unblocked {
			response.Unblocked = append(response.Unblocked, change)
		}
		if change.ClassificationChanged {
			response.ClassificationChanges = append(response.ClassificationChanges, change)
		}
		if change.HighRisk {
			response.HighRisk = append(response.HighRisk, change)
		}
	}
	return response
}
