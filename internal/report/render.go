package report

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"strings"
	"time"

	"capacityplanner/internal/domain"
)

//go:embed template.html
var pageTemplate string

type bucketView struct {
	Time            string
	CapacitySource  string
	LockID          string
	DemandRPM       string
	EffectiveRPM    string
	DemandTPM       string
	EffectiveTPM    string
	DemandConcur    string
	EffectiveConcur string
	MaxUtilization  string
	UtilClass       string
	DegradationTier int
	CappedByQuota   bool
}

type anomalyView struct {
	Time     string
	Metric   string
	Value    string
	Baseline string
	ZScore   string
}

type lockView struct {
	ID          string
	Window      string
	RPM         string
	TPM         string
	Concurrency string
	Reason      string
}

type pageView struct {
	GeneratedAt  string
	Model        string
	Horizon      int
	Bucket       string
	TierCount    int
	LockCount    int
	AnomalyCount int
	MaxUtil      string
	Tiers        []domain.TieredAction
	ChartRPM     template.HTML
	ChartTPM     template.HTML
	ChartConcur  template.HTML
	Buckets      []bucketView
	Anomalies    []anomalyView
	Locks        []lockView
}

func pct(v float64) string { return fmt.Sprintf("%.1f%%", v*100) }

func utilClass(v float64) string {
	switch {
	case v >= 1.1:
		return "crit"
	case v >= 0.95:
		return "warn"
	case v >= 0.8:
		return "busy"
	default:
		return "ok"
	}
}

// Render writes the planning page built strictly from the plan document.
func Render(w io.Writer, plan domain.PlanDocument) error {
	view := pageView{
		GeneratedAt:  plan.GeneratedAt.Format(time.RFC3339),
		Model:        plan.Model,
		Horizon:      plan.Horizon,
		Bucket:       plan.Bucket.String(),
		TierCount:    len(plan.Tiers),
		LockCount:    len(plan.LockSummary),
		AnomalyCount: len(plan.Anomalies),
		Tiers:        plan.Tiers,
		Buckets:      make([]bucketView, 0, len(plan.Buckets)),
		Anomalies:    make([]anomalyView, 0, len(plan.Anomalies)),
		Locks:        make([]lockView, 0, len(plan.LockSummary)),
	}

	labels := make([]string, len(plan.Buckets))
	demandRPM, effRPM := make([]float64, len(plan.Buckets)), make([]float64, len(plan.Buckets))
	demandTPM, effTPM := make([]float64, len(plan.Buckets)), make([]float64, len(plan.Buckets))
	demandCon, effCon := make([]float64, len(plan.Buckets)), make([]float64, len(plan.Buckets))

	maxUtil := 0.0
	for i, b := range plan.Buckets {
		labels[i] = b.Time.Format("01-02 15:04")
		demandRPM[i], effRPM[i] = b.DemandRPM, b.EffectiveRPM
		demandTPM[i], effTPM[i] = b.DemandTPM, b.EffectiveTPM
		demandCon[i], effCon[i] = b.DemandConcur, b.EffectiveConcur
		if b.MaxUtilization > maxUtil {
			maxUtil = b.MaxUtilization
		}
		view.Buckets = append(view.Buckets, bucketView{
			Time:            b.Time.Format("01-02 15:04"),
			CapacitySource:  b.CapacitySource,
			LockID:          b.LockID,
			DemandRPM:       fmt.Sprintf("%.0f", b.DemandRPM),
			EffectiveRPM:    fmt.Sprintf("%.0f", b.EffectiveRPM),
			DemandTPM:       compactNumber(b.DemandTPM),
			EffectiveTPM:    compactNumber(b.EffectiveTPM),
			DemandConcur:    fmt.Sprintf("%.1f", b.DemandConcur),
			EffectiveConcur: fmt.Sprintf("%.1f", b.EffectiveConcur),
			MaxUtilization:  pct(b.MaxUtilization),
			UtilClass:       utilClass(b.MaxUtilization),
			DegradationTier: b.DegradationTier,
			CappedByQuota:   b.CappedByQuota,
		})
	}
	view.MaxUtil = pct(maxUtil)

	view.ChartRPM = template.HTML(LineChart("RPM 需求与有效容量", labels, []seriesLine{
		{label: "需求 RPM", color: "#2563eb", values: demandRPM},
		{label: "有效容量 RPM", color: "#16a34a", values: effRPM},
	}))
	view.ChartTPM = template.HTML(LineChart("TPM 需求与有效容量", labels, []seriesLine{
		{label: "需求 TPM", color: "#7c3aed", values: demandTPM},
		{label: "有效容量 TPM", color: "#16a34a", values: effTPM},
	}))
	view.ChartConcur = template.HTML(LineChart("并发需求与有效容量", labels, []seriesLine{
		{label: "需求并发", color: "#d97706", values: demandCon},
		{label: "有效并发容量", color: "#16a34a", values: effCon},
	}))

	for _, a := range plan.Anomalies {
		view.Anomalies = append(view.Anomalies, anomalyView{
			Time:     a.Time.Format("01-02 15:04"),
			Metric:   string(a.Metric),
			Value:    fmt.Sprintf("%.0f", a.Value),
			Baseline: fmt.Sprintf("%.0f", a.Baseline),
			ZScore:   fmt.Sprintf("%.2f", a.ZScore),
		})
	}
	for _, lock := range plan.LockSummary {
		view.Locks = append(view.Locks, lockView{
			ID:          lock.ID,
			Window:      lock.Start.Format("01-02 15:04") + " → " + lock.End.Format("01-02 15:04"),
			RPM:         fmt.Sprintf("%.0f", lock.RPM),
			TPM:         compactNumber(lock.TPM),
			Concurrency: fmt.Sprintf("%.1f", lock.Concurrency),
			Reason:      lock.Reason,
		})
	}

	tmpl := template.Must(template.New("page").Funcs(template.FuncMap{
		"lower": strings.ToLower,
		"mulf":  func(a, b float64) float64 { return a * b },
	}).Parse(pageTemplate))
	return tmpl.Execute(w, view)
}
