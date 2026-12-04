package slo

import "fmt"

const (
	StageQueue     = "queue"
	StageInference = "inference"
	StageStream    = "stream"
)

const (
	Percentile    = 95
	DefaultMinPts = 30
)

type Sample struct {
	ID            int64  `json:"id"`
	FeatureType   string `json:"featureType"`
	ContextBucket string `json:"contextBucket"`
	AtUnixMs      int64  `json:"atUnixMs"`
	QueueMs       int64  `json:"queueMs"`
	InferenceMs   int64  `json:"inferenceMs"`
	StreamMs      int64  `json:"streamMs"`
}

func (s Sample) TotalMs() int64 {
	return s.QueueMs + s.InferenceMs + s.StreamMs
}

func (s Sample) StageMs(stage string) (int64, error) {
	switch stage {
	case StageQueue:
		return s.QueueMs, nil
	case StageInference:
		return s.InferenceMs, nil
	case StageStream:
		return s.StreamMs, nil
	default:
		return 0, fmt.Errorf("unknown stage %q", stage)
	}
}

func BucketKey(featureType, contextBucket string) string {
	return featureType + "/" + contextBucket
}

type StageTarget struct {
	Stage       string `json:"stage"`
	TargetP95Ms int64  `json:"targetP95Ms"`
}

type Threshold struct {
	FeatureType   string        `json:"featureType"`
	ContextBucket string        `json:"contextBucket"`
	Percentile    int           `json:"percentile"`
	TotalP95Ms    int64         `json:"totalP95Ms"`
	Stages        []StageTarget `json:"stages"`
}

func (t Threshold) Key() string {
	return BucketKey(t.FeatureType, t.ContextBucket)
}

func (t Threshold) StageTarget(stage string) (int64, bool) {
	for _, s := range t.Stages {
		if s.Stage == stage {
			return s.TargetP95Ms, true
		}
	}
	return 0, false
}

type Protection struct {
	MinSamples            int  `json:"minSamples"`
	WindowSampleLimit     int  `json:"windowSampleLimit"`
	WindowDurationSeconds int  `json:"windowDurationSeconds"`
	AutoDegradeEnabled    bool `json:"autoDegradeEnabled"`
	CooldownSeconds       int  `json:"cooldownSeconds"`
}

type StageObservation struct {
	Stage      string `json:"stage"`
	ObservedMs int64  `json:"observedP95Ms"`
	TargetMs   int64  `json:"targetP95Ms"`
	Breach     bool   `json:"breach"`
}

type Evaluation struct {
	FeatureType     string             `json:"featureType"`
	ContextBucket   string             `json:"contextBucket"`
	SampleCount     int                `json:"sampleCount"`
	MinSamples      int                `json:"minSamples"`
	Sufficient      bool               `json:"sufficient"`
	TotalObservedMs int64              `json:"totalObservedP95Ms"`
	TotalTargetMs   int64              `json:"totalTargetP95Ms"`
	TotalBreach     bool               `json:"totalBreach"`
	Stages          []StageObservation `json:"stages"`
	BreachedStages  []string           `json:"breachedStages"`
}

func (e Evaluation) AnyBreach() bool {
	return e.TotalBreach || len(e.BreachedStages) > 0
}
