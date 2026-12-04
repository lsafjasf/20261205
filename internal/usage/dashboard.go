package usage

import (
	"sort"
	"time"
)

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type FilterOptions struct {
	Functions []Option `json:"functions"`
	Models    []Option `json:"models"`
}

type CaliberVersionView struct {
	Version       string    `json:"version"`
	Label         string    `json:"label"`
	EffectiveFrom time.Time `json:"effectiveFrom"`
	Current       bool      `json:"current"`
}

type LatePreview struct {
	ID             string    `json:"id"`
	OccurredAt     time.Time `json:"occurredAt"`
	ReceivedAt     time.Time `json:"receivedAt"`
	Function       string    `json:"function"`
	FunctionName   string    `json:"functionName"`
	Model          string    `json:"model"`
	Calls          int64     `json:"calls"`
	ToolCostMicros int64     `json:"toolCostMicros"`
}

type LateOverview struct {
	Total         int           `json:"total"`
	Pending       int           `json:"pending"`
	HasBaseExport bool          `json:"hasBaseExport"`
	BaseExportID  string        `json:"baseExportId,omitempty"`
	PendingEvents []LatePreview `json:"pendingEvents"`
}

type Dashboard struct {
	Tenant          TenantInfo           `json:"tenant"`
	Period          Period               `json:"period"`
	Filters         Filters              `json:"filters"`
	Summary         Metrics              `json:"summary"`
	Rows            []UsageRow           `json:"rows"`
	Options         FilterOptions        `json:"options"`
	Caliber         CaliberSnapshot      `json:"caliber"`
	CaliberVersions []CaliberVersionView `json:"caliberVersions"`
	LateData        LateOverview         `json:"lateData"`
	Exports         []ExportRecord       `json:"exports"`
	ServerTime      time.Time            `json:"serverTime"`
}

func DefaultPeriod(snapshot DataSnapshot, at time.Time) (Period, error) {
	caliber, err := selectCaliber(snapshot.Calibers, at)
	if err != nil {
		return Period{}, err
	}
	loc, err := time.LoadLocation(caliber.Timezone)
	if err != nil {
		return Period{}, err
	}
	var earliest, latest time.Time
	for _, e := range snapshot.Usage {
		if earliest.IsZero() || e.OccurredAt.Before(earliest) {
			earliest = e.OccurredAt
		}
		if latest.IsZero() || e.OccurredAt.After(latest) {
			latest = e.OccurredAt
		}
	}
	for _, e := range snapshot.Late {
		if earliest.IsZero() || e.OccurredAt.Before(earliest) {
			earliest = e.OccurredAt
		}
		if latest.IsZero() || e.OccurredAt.After(latest) {
			latest = e.OccurredAt
		}
	}
	if earliest.IsZero() {
		now := at.In(loc)
		earliest = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		latest = now
	}
	return Period{
		From:     earliest.In(loc).Format("2006-01-02"),
		To:       latest.In(loc).Format("2006-01-02"),
		Timezone: caliber.Timezone,
	}, nil
}

func BuildDashboard(snapshot DataSnapshot, period Period, filters Filters, at time.Time) (Dashboard, error) {
	filters = NormalizeFilters(filters)
	caliber, err := selectCaliber(snapshot.Calibers, at)
	if err != nil {
		return Dashboard{}, err
	}
	aggregate, err := aggregateEvents(snapshot.Tenant.ID, appendEvents(snapshot.Usage, snapshot.Late), period, filters, caliber.Rates)
	if err != nil {
		return Dashboard{}, err
	}
	start, end, err := period.bounds()
	if err != nil {
		return Dashboard{}, err
	}
	lateTotal := 0
	for _, e := range snapshot.Late {
		if e.TenantID == snapshot.Tenant.ID && withinPeriod(e, start, end) && matchesFilters(e, filters) {
			lateTotal++
		}
	}
	base := latestMatchingExport(snapshot.Exports, snapshot.Tenant.ID, period, filters)
	pending := PendingLateEvents(snapshot, period, filters, at)
	lateOverview := LateOverview{
		Total:         lateTotal,
		Pending:       len(pending),
		HasBaseExport: base != nil,
		PendingEvents: make([]LatePreview, 0, len(pending)),
	}
	if base != nil {
		lateOverview.BaseExportID = base.ID
	}
	for _, e := range pending {
		lateOverview.PendingEvents = append(lateOverview.PendingEvents, LatePreview{
			ID:             e.ID,
			OccurredAt:     e.OccurredAt,
			ReceivedAt:     e.ReceivedAt,
			Function:       e.Function,
			FunctionName:   FunctionLabel(e.Function),
			Model:          e.Model,
			Calls:          e.Calls,
			ToolCostMicros: e.ToolCostMicros,
		})
	}
	versions := make([]CaliberVersionView, 0, len(snapshot.Calibers))
	for _, v := range snapshot.Calibers {
		versions = append(versions, CaliberVersionView{
			Version:       v.Version,
			Label:         v.Label,
			EffectiveFrom: v.EffectiveFrom,
			Current:       v.Version == caliber.Version,
		})
	}
	return Dashboard{
		Tenant:          snapshot.Tenant,
		Period:          period,
		Filters:         filters,
		Summary:         aggregate.Summary,
		Rows:            aggregate.Rows,
		Options:         buildOptions(appendEvents(snapshot.Usage, snapshot.Late)),
		Caliber:         snapshotCaliber(caliber, at),
		CaliberVersions: versions,
		LateData:        lateOverview,
		Exports:         snapshot.Exports,
		ServerTime:      at,
	}, nil
}

func appendEvents(a, b []Event) []Event {
	combined := make([]Event, 0, len(a)+len(b))
	combined = append(combined, a...)
	combined = append(combined, b...)
	return combined
}

func buildOptions(events []Event) FilterOptions {
	seenFunctions := make(map[string]bool)
	seenModels := make(map[string]bool)
	for _, e := range events {
		seenFunctions[e.Function] = true
		seenModels[e.Model] = true
	}
	functionValues := make([]string, 0, len(seenFunctions))
	for value := range seenFunctions {
		functionValues = append(functionValues, value)
	}
	modelValues := make([]string, 0, len(seenModels))
	for value := range seenModels {
		modelValues = append(modelValues, value)
	}
	sort.Strings(functionValues)
	sort.Strings(modelValues)
	functions := []Option{{Value: "all", Label: "全部功能"}}
	for _, value := range functionValues {
		functions = append(functions, Option{Value: value, Label: FunctionLabel(value)})
	}
	models := []Option{{Value: "all", Label: "全部模型"}}
	for _, value := range modelValues {
		models = append(models, Option{Value: value, Label: value})
	}
	return FilterOptions{Functions: functions, Models: models}
}
