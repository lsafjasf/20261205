// Package drift compares a tenant's actual AI configuration (routes,
// prompts, models, tool permissions) against the approved baseline,
// locates the precise manual change (dimension/entity/field/path/actor),
// and classifies each drift as auto-fixable or approval-required.
package drift

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/validate"
)

// DimensionOrder defines the stable display order of the four surfaces.
var DimensionOrder = []string{
	model.DimensionRoute,
	model.DimensionPrompt,
	model.DimensionModel,
	model.DimensionTool,
}

// Detect runs the full comparison and returns a report.
func Detect(baseline *model.Baseline, actual *model.ActualState, issues []model.Issue, at time.Time) *model.Report {
	now := at.Format(time.RFC3339)
	cfg := actual.Config
	if cfg.TenantID == "" {
		cfg.TenantID = actual.TenantID
	}

	events := indexEditEvents(actual.EditLog)
	var drifts []model.Drift
	drifts = append(drifts, diffRoutes(baseline.Config.Routes, cfg.Routes, cfg.TenantID, now, events)...)
	drifts = append(drifts, diffPrompts(baseline.Config.Prompts, cfg.Prompts, cfg.TenantID, now, events)...)
	drifts = append(drifts, diffModels(baseline.Config.Models, cfg.Models, cfg.TenantID, now, events)...)
	drifts = append(drifts, diffTools(baseline.Config.ToolPermissions, cfg.ToolPermissions, cfg.TenantID, now, events)...)

	for i := range drifts {
		classify(&drifts[i])
		attribute(&drifts[i], events)
	}
	sortDrifts(drifts)

	report := &model.Report{
		TenantID:         cfg.TenantID,
		GeneratedAt:      now,
		BaselineVersion:  baseline.Version,
		BaselineSHA256:   baseline.SHA256,
		ActualUpdatedAt:  actual.UpdatedAt,
		ValidationIssues: issues,
		Drifts:           drifts,
	}
	report.Summary = summarize(report)
	return report
}

type eventIndex struct {
	byField  map[string]model.EditEvent
	byEntity map[string]model.EditEvent
}

func eventKey(dimension, entity, field string) string {
	return dimension + "|" + entity + "|" + field
}

func indexEditEvents(events []model.EditEvent) eventIndex {
	idx := eventIndex{byField: map[string]model.EditEvent{}, byEntity: map[string]model.EditEvent{}}
	for _, e := range events {
		if e.Field != "" {
			idx.byField[eventKey(e.Dimension, e.EntityID, e.Field)] = e
		}
		idx.byEntity[eventKey(e.Dimension, e.EntityID, "")] = e
	}
	return idx
}

func driftID(dimension, entityID, field string, kind model.ChangeKind) string {
	key := strings.Join([]string{dimension, entityID, field, string(kind)}, "|")
	sum := sha256.Sum256([]byte(key))
	return "DRF-" + strings.ToUpper(hex.EncodeToString(sum[:6]))
}

func newDrift(tenant, dimension, entityID, entityName, field, path string, kind model.ChangeKind,
	baselineValue, actualValue any, severity model.Severity, now string) model.Drift {
	return model.Drift{
		ID:          driftID(dimension, entityID, field, kind),
		TenantID:    tenant,
		Dimension:   dimension,
		DimensionCN: model.DimensionCN(dimension),
		EntityID:    entityID,
		EntityName:  entityName,
		Field:       field,
		Path:        path,
		Kind:        kind,
		Baseline:    baselineValue,
		Actual:      actualValue,
		Severity:    severity,
		Manual:      true,
		Origin:      "unlogged-manual-change",
		DetectedAt:  now,
	}
}

func attribute(d *model.Drift, events eventIndex) {
	if e, ok := events.byField[eventKey(d.Dimension, d.EntityID, d.Field)]; ok && d.Field != "" {
		applyEvent(d, e)
		return
	}
	if e, ok := events.byEntity[eventKey(d.Dimension, d.EntityID, "")]; ok {
		applyEvent(d, e)
		return
	}
	d.Origin = "unlogged-manual-change"
}

func applyEvent(d *model.Drift, e model.EditEvent) {
	d.Origin = "manual-edit-log"
	d.EditEventID = e.ID
	d.Actor = e.Actor
	d.EditAt = e.At
}

// classify applies the remediation policy: numeric guardrail fields on
// baseline-known entities are auto-revertible; everything semantic,
// structural or authorization-related enters approval.
func classify(d *model.Drift) {
	d.DimensionCN = model.DimensionCN(d.Dimension)
	switch d.Dimension {
	case model.DimensionRoute:
		switch d.Field {
		case "timeoutMs", "rateLimitRpm":
			d.AutoFixable = true
			d.FixAction = "restore-baseline-value"
			d.Policy = "数值型防护阈值漂移，恢复基线值不改变流量走向，可自动修复"
		default:
			d.Policy = "路由目标/路径/方法/模型引用/启停影响请求走向，手工改动须审批"
		}
	case model.DimensionModel:
		if d.Field == "maxTokens" {
			d.AutoFixable = true
			d.FixAction = "restore-baseline-value"
			d.Policy = "输出上限为资源护栏，恢复基线值可自动修复"
		} else {
			d.Policy = "模型身份/提供方/能力/成本/启停影响请求能力与计费，须审批"
		}
	case model.DimensionPrompt:
		d.Policy = "提示词内容或版本变更直接影响生成结果与安全，须人工审批"
	case model.DimensionTool:
		d.Policy = "工具权限属于授权边界调整（尤其高风险工具），须人工审批"
	}
	if d.Kind != model.ChangeChanged {
		d.AutoFixable = false
		d.FixAction = "enter-approval"
		d.Policy = "新增/删除条目属于结构性变更，自动删除或恢复都有破坏性，须审批"
		return
	}
	if !d.AutoFixable {
		d.FixAction = "enter-approval"
	}
}

func summarize(r *model.Report) model.Summary {
	s := model.Summary{
		ByDimension: map[string]int{}, ByKind: map[string]int{}, BySeverity: map[string]int{},
	}
	for _, issue := range r.ValidationIssues {
		if issue.Level == "error" {
			s.ValidationErrors++
		} else {
			s.ValidationWarnings++
		}
	}
	for _, d := range r.Drifts {
		s.Total++
		s.ByDimension[d.Dimension]++
		s.ByKind[string(d.Kind)]++
		s.BySeverity[string(d.Severity)]++
		if d.AutoFixable {
			s.AutoFixable++
		} else {
			s.ApprovalRequired++
		}
		if d.Origin == "manual-edit-log" {
			s.ManualConfirmed++
		}
	}
	return s
}

func sortDrifts(drifts []model.Drift) {
	rank := map[string]int{}
	for i, dim := range DimensionOrder {
		rank[dim] = i
	}
	sort.SliceStable(drifts, func(i, j int) bool {
		if rank[drifts[i].Dimension] != rank[drifts[j].Dimension] {
			return rank[drifts[i].Dimension] < rank[drifts[j].Dimension]
		}
		if drifts[i].EntityID != drifts[j].EntityID {
			return drifts[i].EntityID < drifts[j].EntityID
		}
		return drifts[i].Field < drifts[j].Field
	})
}

// RiskMarkersOf is a small helper re-exporting prompt risk scanning for the
// mock/remediation layers without them importing validate directly where
// drift semantics are concerned.
func RiskMarkersOf(template string) []string { return validate.PromptRiskMarkers(template) }

// FormatValue renders a drift value for terminal/HTML display.
func FormatValue(v any) string {
	if v == nil {
		return "（无）"
	}
	switch entity := v.(type) {
	case model.Route:
		return compactEntityJSON(entity)
	case model.Prompt:
		return compactEntityJSON(entity)
	case model.Model:
		return compactEntityJSON(entity)
	case model.ToolPermission:
		return compactEntityJSON(entity)
	case map[string]any:
		return compactEntityJSON(entity)
	case []any:
		return compactEntityJSON(entity)
	}
	switch val := v.(type) {
	case []string:
		if len(val) == 0 {
			return "[]"
		}
		return "[" + strings.Join(val, ", ") + "]"
	case string:
		if len(val) > 80 {
			return val[:80] + "…"
		}
		return val
	case bool:
		if val {
			return "true（允许/启用）"
		}
		return "false（拒绝/停用）"
	default:
		return fmt.Sprintf("%v", val)
	}
}

func compactEntityJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	s := string(raw)
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}
