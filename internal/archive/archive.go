package archive

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sloagent/internal/slo"
)

type StageObservation struct {
	Stage      string `json:"stage"`
	ObservedMs int64  `json:"observedP95Ms"`
	TargetMs   int64  `json:"targetP95Ms"`
	Breach     bool   `json:"breach"`
}

type WindowEntry struct {
	FeatureType   string             `json:"featureType"`
	ContextBucket string             `json:"contextBucket"`
	WindowKey     string             `json:"windowKey"`
	Retained      int                `json:"retainedSamples"`
	MinSamples    int                `json:"minSamples"`
	Sufficient    bool               `json:"sufficient"`
	ObservedAt    string             `json:"observedAt"`
	Stages        []StageObservation `json:"stages"`
	Samples       []slo.Sample       `json:"samples"`
}

type Archive struct {
	SchemaVersion          int                     `json:"schemaVersion"`
	UpdatedAt              string                  `json:"updatedAt"`
	Protection             slo.Protection          `json:"protection"`
	Thresholds             []slo.Threshold         `json:"thresholds"`
	SampleWindows          []WindowEntry           `json:"sampleWindows"`
	AutoDegradationRecords []slo.DegradationRecord `json:"autoDegradationRecords"`
}

func Load(path string) (*Archive, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var a Archive
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, err
	}
	if a.SampleWindows == nil {
		a.SampleWindows = []WindowEntry{}
	}
	if a.AutoDegradationRecords == nil {
		a.AutoDegradationRecords = []slo.DegradationRecord{}
	}
	return &a, nil
}

func Save(path string, a *Archive) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
