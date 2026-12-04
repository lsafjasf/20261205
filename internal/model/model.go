package model

import "time"

type Sample struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type MockClassification struct {
	SampleID   string  `json:"sampleId"`
	Category   string  `json:"category"`
	Confidence float64 `json:"confidence"`
}

type PolicyRef struct {
	Version     string `json:"version"`
	Description string `json:"description"`
}

type Evaluation struct {
	PolicyVersion  string  `json:"policyVersion"`
	RawCategory    string  `json:"rawCategory"`
	Classification string  `json:"classification"`
	Confidence     float64 `json:"confidence"`
	Blocked        bool    `json:"blocked"`
	HighRisk       bool    `json:"highRisk"`
}

type Review struct {
	SampleID   string    `json:"sampleId"`
	Reviewer   string    `json:"reviewer"`
	Note       string    `json:"note,omitempty"`
	ReviewedAt time.Time `json:"reviewedAt"`
}

type DiffItem struct {
	SampleID              string     `json:"sampleId"`
	Text                  string     `json:"text"`
	Old                   Evaluation `json:"old"`
	New                   Evaluation `json:"new"`
	NewlyBlocked          bool       `json:"newlyBlocked"`
	Unblocked             bool       `json:"unblocked"`
	ClassificationChanged bool       `json:"classificationChanged"`
	HighRisk              bool       `json:"highRisk"`
	HighRiskReasons       []string   `json:"highRiskReasons,omitempty"`
	Review                *Review    `json:"review,omitempty"`
}

type Summary struct {
	SampleCount           int `json:"sampleCount"`
	NewlyBlocked          int `json:"newlyBlocked"`
	Unblocked             int `json:"unblocked"`
	ClassificationChanged int `json:"classificationChanged"`
	HighRisk              int `json:"highRisk"`
	HighRiskReviewed      int `json:"highRiskReviewed"`
}

type ReleaseState struct {
	Status     string     `json:"status"`
	ReleasedAt *time.Time `json:"releasedAt,omitempty"`
	ReleasedBy string     `json:"releasedBy,omitempty"`
}

type BlockChanges struct {
	NewlyBlocked []DiffItem `json:"newlyBlocked"`
	Unblocked    []DiffItem `json:"unblocked"`
}

type Snapshot struct {
	ID                    string       `json:"id"`
	CreatedAt             time.Time    `json:"createdAt"`
	OldPolicy             PolicyRef    `json:"oldPolicy"`
	NewPolicy             PolicyRef    `json:"newPolicy"`
	Summary               Summary      `json:"summary"`
	Changes               []DiffItem   `json:"changes"`
	BlockChanges          BlockChanges `json:"blockChanges"`
	ClassificationChanges []DiffItem   `json:"classificationChanges"`
	HighRiskIDs           []string     `json:"highRiskSampleIds"`
	HighRiskItems         []DiffItem   `json:"highRiskItems"`
	Release               ReleaseState `json:"release"`
	SnapshotFile          string       `json:"snapshotFile,omitempty"`
}

func (s *Snapshot) RecalculateSummary() {
	s.Summary.NewlyBlocked = 0
	s.Summary.Unblocked = 0
	s.Summary.ClassificationChanged = 0
	s.Summary.HighRisk = 0
	s.Summary.HighRiskReviewed = 0
	s.BlockChanges = BlockChanges{
		NewlyBlocked: make([]DiffItem, 0),
		Unblocked:    make([]DiffItem, 0),
	}
	s.ClassificationChanges = make([]DiffItem, 0)
	s.HighRiskItems = make([]DiffItem, 0)
	s.HighRiskIDs = make([]string, 0)
	for i := range s.Changes {
		change := &s.Changes[i]
		if change.NewlyBlocked {
			s.Summary.NewlyBlocked++
			s.BlockChanges.NewlyBlocked = append(s.BlockChanges.NewlyBlocked, *change)
		}
		if change.Unblocked {
			s.Summary.Unblocked++
			s.BlockChanges.Unblocked = append(s.BlockChanges.Unblocked, *change)
		}
		if change.ClassificationChanged {
			s.Summary.ClassificationChanged++
			s.ClassificationChanges = append(s.ClassificationChanges, *change)
		}
		if change.HighRisk {
			s.Summary.HighRisk++
			s.HighRiskItems = append(s.HighRiskItems, *change)
			s.HighRiskIDs = append(s.HighRiskIDs, change.SampleID)
			if change.Review != nil {
				s.Summary.HighRiskReviewed++
			}
		}
	}
}
