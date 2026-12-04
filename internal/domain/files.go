package domain

import (
	"time"
)

const SchemaVersion = 1

type ReviewsFile struct {
	SchemaVersion int            `json:"schemaVersion"`
	UpdatedAt     time.Time      `json:"updatedAt"`
	Records       []ManualRecord `json:"records"`
}

type InvalidationsFile struct {
	SchemaVersion int                  `json:"schemaVersion"`
	UpdatedAt     time.Time            `json:"updatedAt"`
	Records       []InvalidationRecord `json:"records"`
}

type RuntimeFile struct {
	SchemaVersion   int                       `json:"schemaVersion"`
	UpdatedAt       time.Time                 `json:"updatedAt"`
	ActiveVersions  map[string]string         `json:"activeVersions"`
	RecognitionRuns map[string]map[string]int `json:"recognitionRuns"`
}

func CloneStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func CloneTimePtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func CloneRegion(region Region) Region {
	return region
}

func CloneManualRecord(record ManualRecord) ManualRecord {
	record.TextOverride = CloneStringPtr(record.TextOverride)
	record.ConfirmedAt = CloneTimePtr(record.ConfirmedAt)
	record.Region = CloneRegion(record.Region)
	return record
}

func (record ManualRecord) Reference() ManualReference {
	status := StatusPending
	switch {
	case record.Deleted:
		status = StatusDeleted
	case record.Confirmed:
		status = StatusConfirmed
	}
	text := record.Region.Text
	if record.TextOverride != nil {
		text = *record.TextOverride
	}
	return ManualReference{
		RegionID:  record.RegionID,
		Label:     record.Region.Label,
		Text:      text,
		BBox:      record.Region.BBox,
		Status:    status,
		Confirmed: record.Confirmed,
		Deleted:   record.Deleted,
		UpdatedAt: record.UpdatedAt,
	}
}
