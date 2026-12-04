// Package pipeline 编排事件入库、脱敏、版本留痕与异常关联。
package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"secfeed/internal/anomaly"
	"secfeed/internal/mask"
	"secfeed/internal/model"
	"secfeed/internal/storage"
)

// IngestRequest 是一条新事件的入库请求（payload 可为含明文敏感数据）。
type IngestRequest struct {
	CorrelationID string         `json:"correlation_id"`
	Type          string         `json:"type"`
	Timestamp     time.Time      `json:"timestamp"`
	Actor         string         `json:"actor"`
	Payload       map[string]any `json:"payload"`
	Source        string         `json:"source"`
}

// BackfillRequest 是补录请求。补录产生新事件，绝不修改原事件。
type BackfillRequest struct {
	CorrelationID string         `json:"correlation_id"`
	RefEventID    string         `json:"ref_event_id"`
	Type          string         `json:"type"`
	Timestamp     time.Time      `json:"timestamp"`
	Actor         string         `json:"actor"`
	Payload       map[string]any `json:"payload"`
	Reason        string         `json:"reason"`
}

// EventView 是事件页所需的完整视图，全部来自存储结果。
type EventView struct {
	CorrelationID string                `json:"correlation_id"`
	Events        []model.Event         `json:"events"`
	Versions      []model.VersionRecord `json:"versions"`
	Evidence      []model.Evidence      `json:"evidence"`
	Anomalies     []anomaly.Match       `json:"anomalies"`
	ReusedTokens  map[string]int        `json:"reused_tokens"`
}

// Pipeline 是应用服务入口。
type Pipeline struct {
	store   *storage.Store
	masker  *mask.Masker
	anomaly *anomaly.Engine
}

// New 组装管线。
func New(store *storage.Store, masker *mask.Masker, engine *anomaly.Engine) *Pipeline {
	return &Pipeline{store: store, masker: masker, anomaly: engine}
}

// Ingest 对请求脱敏后追加为新事件，并写入 create 版本留痕。
func (p *Pipeline) Ingest(req IngestRequest) (model.Event, error) {
	if req.CorrelationID == "" {
		return model.Event{}, errors.New("pipeline: correlation_id 必填")
	}
	if !model.ValidType(req.Type) {
		return model.Event{}, fmt.Errorf("pipeline: 非法事件类型 %q", req.Type)
	}
	ts := req.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	source := req.Source
	if source == "" {
		source = model.SourceIngest
	}

	ev := model.Event{
		EventID:       "EVT-" + p.deterministicID(req.CorrelationID, req.Type, ts, req.Actor, req.Payload),
		CorrelationID: req.CorrelationID,
		Type:          req.Type,
		Timestamp:     ts,
		Actor:         p.masker.MaskContent(req.Actor),
		Payload:       p.masker.MaskMap(req.Payload),
		Version:       1,
		Status:        model.StatusActive,
		Source:        source,
		CreatedAt:     time.Now().UTC(),
	}
	if err := p.store.AppendEvent(ev); err != nil {
		return model.Event{}, err
	}

	rec := model.VersionRecord{
		VersionID:     "VER-" + newID(),
		EventID:       ev.EventID,
		CorrelationID: ev.CorrelationID,
		Action:        model.ActionCreate,
		Timestamp:     ev.CreatedAt,
		Operator:      ev.Actor,
		Snapshot:      &ev,
	}
	if err := p.store.AppendVersion(rec); err != nil {
		return model.Event{}, err
	}
	return ev, nil
}

// Backfill 补录事件：生成独立新事件并引用原事件，原证据与原事件不变。
func (p *Pipeline) Backfill(req BackfillRequest) (model.Event, model.VersionRecord, error) {
	if req.CorrelationID == "" {
		return model.Event{}, model.VersionRecord{}, errors.New("pipeline: correlation_id 必填")
	}
	if !model.ValidType(req.Type) {
		return model.Event{}, model.VersionRecord{}, fmt.Errorf("pipeline: 非法事件类型 %q", req.Type)
	}
	original, err := p.store.GetEvent(req.RefEventID)
	if err != nil {
		return model.Event{}, model.VersionRecord{}, err
	}
	if original.CorrelationID != req.CorrelationID {
		return model.Event{}, model.VersionRecord{}, errors.New("pipeline: 补录事件与原事件关联 ID 不一致")
	}

	ts := req.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	ev := model.Event{
		EventID:       "EVT-" + p.deterministicID(req.CorrelationID, "backfill-"+req.Type, ts, req.Actor, req.Payload),
		CorrelationID: req.CorrelationID,
		Type:          req.Type,
		Timestamp:     ts,
		Actor:         p.masker.MaskContent(req.Actor),
		Payload:       p.masker.MaskMap(req.Payload),
		Version:       1,
		Status:        model.StatusActive,
		Source:        model.SourceBackfill,
		RefEventID:    req.RefEventID,
		CreatedAt:     time.Now().UTC(),
	}
	if err := p.store.AppendEvent(ev); err != nil {
		return model.Event{}, model.VersionRecord{}, err
	}

	rec := model.VersionRecord{
		VersionID:     "VER-" + newID(),
		EventID:       ev.EventID,
		CorrelationID: ev.CorrelationID,
		Action:        model.ActionBackfill,
		Timestamp:     ev.CreatedAt,
		Operator:      ev.Actor,
		Reason:        req.Reason,
		Snapshot:      &ev,
	}
	if err := p.store.AppendVersion(rec); err != nil {
		return model.Event{}, model.VersionRecord{}, err
	}

	// 补录后再次读取原事件，确认其未被改动。
	after, err := p.store.GetEvent(req.RefEventID)
	if err != nil || after.EventID != original.EventID || after.Version != original.Version {
		return model.Event{}, model.VersionRecord{}, errors.New("pipeline: 补录不得修改原事件")
	}
	return ev, rec, nil
}

// Revoke 撤销事件；已确认攻击证据的事件会被存储层拒绝。
func (p *Pipeline) Revoke(eventID, operator, reason string) (model.Event, model.VersionRecord, error) {
	return p.store.RevokeEvent(eventID, p.masker.MaskContent(operator), reason, time.Now().UTC())
}

// ConfirmEvidence 确认攻击证据，证据快照与校验和由存储层固化。
func (p *Pipeline) ConfirmEvidence(eventID, confirmedBy, reason string) (model.Evidence, error) {
	return p.store.ConfirmEvidence(eventID, p.masker.MaskContent(confirmedBy), reason, time.Now().UTC())
}

// ViewCorrelation 构建单个关联 ID 的事件页视图，数据全部取自存储结果。
func (p *Pipeline) ViewCorrelation(correlationID string) (EventView, error) {
	events := p.store.Events()
	var scoped []model.Event
	for _, ev := range events {
		if ev.CorrelationID == correlationID {
			scoped = append(scoped, ev)
		}
	}
	if len(scoped) == 0 {
		return EventView{}, storage.ErrNotFound
	}
	sort.SliceStable(scoped, func(i, j int) bool {
		return scoped[i].Timestamp.Before(scoped[j].Timestamp)
	})

	var versions []model.VersionRecord
	for _, rec := range p.store.Versions() {
		if rec.CorrelationID == correlationID {
			versions = append(versions, rec)
		}
	}
	var evidence []model.Evidence
	for _, evd := range p.store.Evidence() {
		if evd.CorrelationID == correlationID {
			evidence = append(evidence, evd)
		}
	}

	return EventView{
		CorrelationID: correlationID,
		Events:        scoped,
		Versions:      versions,
		Evidence:      evidence,
		Anomalies:     p.anomaly.MatchCorrelation(correlationID, scoped),
		ReusedTokens:  p.masker.ReusedTokens(),
	}, nil
}

// ListCorrelations 返回全部关联 ID，供事件索引页使用。
func (p *Pipeline) ListCorrelations() []string {
	return storage.SortedCorrelationIDs(p.store.Events())
}

// MaskerStats 暴露脱敏统计。
func (p *Pipeline) MaskerStats() mask.Stats {
	return p.masker.Stats()
}

// deterministicID 基于事件内容生成稳定 ID，重复提交同一事件不会产生新标识。
func (p *Pipeline) deterministicID(correlationID, typ string, ts time.Time, actor string, payload map[string]any) string {
	raw, _ := json.Marshal(struct {
		CorrelationID string         `json:"c"`
		Type          string         `json:"t"`
		Timestamp     time.Time      `json:"ts"`
		Actor         string         `json:"a"`
		Payload       map[string]any `json:"p"`
	}{correlationID, typ, ts, actor, payload})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:12]
}

func newID() string {
	return storage.RandomID()
}
