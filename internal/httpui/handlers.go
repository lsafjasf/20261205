package httpui

import (
	"net/http"
	"time"
)

type windowView struct {
	Key           string `json:"key"`
	FeatureType   string `json:"featureType"`
	ContextBucket string `json:"contextBucket"`
	ActiveSamples int    `json:"activeSamples"`
	MinSamples    int    `json:"minSamples"`
	Sufficient    bool   `json:"sufficient"`
}

func (s *Server) handleWindows(w http.ResponseWriter, _ *http.Request) {
	nowMs := time.Now().UnixMilli()
	snapshot := s.collector.Snapshot(nowMs)
	views := make([]windowView, 0, len(s.thresholds))
	for _, t := range s.thresholds {
		key := t.Key()
		count := len(snapshot[key])
		views = append(views, windowView{
			Key:           key,
			FeatureType:   t.FeatureType,
			ContextBucket: t.ContextBucket,
			ActiveSamples: count,
			MinSamples:    s.protection.MinSamples,
			Sufficient:    count >= s.protection.MinSamples,
		})
	}
	writeJSON(w, views)
}

func (s *Server) handleRecords(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.collector.Records())
}
