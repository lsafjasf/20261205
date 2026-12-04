// Package planner turns a forecast into concrete capacity decisions. Manual
// locks take precedence over ordinary forecasts; when capacity is
// insufficient, tiered degradation is selected per bucket.
package planner

import (
	"time"

	"capacityplanner/internal/domain"
)

// DefaultTiers is the layered degradation policy, evaluated low -> high.
func DefaultTiers() []domain.TieredAction {
	return []domain.TieredAction{
		{
			Tier: 1, Name: "限速与排队", TriggerAt: 0.80, RecoverRate: 0.15,
			Description: "非核心请求令牌桶限速并进入队列，削平瞬时峰值，保障实时请求优先。",
		},
		{
			Tier: 2, Name: "上下文压缩与小模型分流", TriggerAt: 0.95, RecoverRate: 0.30,
			Description: "截断/摘要历史上下文降低 token 占用，可降级任务分流到小模型，减少 TPM 压力。",
		},
		{
			Tier: 3, Name: "熔断保核心", TriggerAt: 1.10, RecoverRate: 0.55,
			Description: "拒绝低优先级新请求并开启熔断，仅保留核心链路，防止整体雪崩。",
		},
	}
}

func seriesByMetric(doc domain.ForecastDocument) map[domain.Metric]domain.SeriesForecast {
	out := make(map[domain.Metric]domain.SeriesForecast, len(doc.Series))
	for _, s := range doc.Series {
		out[s.Metric] = s
	}
	return out
}

func lockAt(locks []domain.LockedCapacity, model string, t time.Time) (domain.LockedCapacity, bool) {
	for _, lock := range locks {
		if lock.Model == model && lock.Active(t) {
			return lock, true
		}
	}
	return domain.LockedCapacity{}, false
}

func maxUtilization(rpmDemand, tpmDemand, concurDemand, rpmCap, tpmCap, concurCap float64) float64 {
	util := 0.0
	if rpmCap > 0 {
		util = max(util, rpmDemand/rpmCap)
	}
	if tpmCap > 0 {
		util = max(util, tpmDemand/tpmCap)
	}
	if concurCap > 0 {
		util = max(util, concurDemand/concurCap)
	}
	return util
}

// tierFor maps a utilization ratio onto the highest triggered tier (0 = none).
func tierFor(tiers []domain.TieredAction, utilization float64) int {
	selected := 0
	for _, tier := range tiers {
		if utilization >= tier.TriggerAt {
			selected = tier.Tier
		}
	}
	return selected
}

// Build evaluates every forecast bucket against quota and manual locks.
func Build(forecast domain.ForecastDocument, quota domain.Quota, locks []domain.LockedCapacity, now time.Time) domain.PlanDocument {
	series := seriesByMetric(forecast)
	req := series[domain.MetricRequests]
	ctx := series[domain.MetricContext]
	concur := series[domain.MetricConcur]
	tiers := DefaultTiers()

	buckets := make([]domain.BucketPlan, 0, len(req.Buckets))
	for i, rb := range req.Buckets {
		t := rb.Time

		// 容量规划取预测上界（保守口径），保证峰值时段也有预留。
		demandRPM := rb.Upper
		demandTPM := demandRPM * ctx.Buckets[i].Upper
		demandConcur := concur.Buckets[i].Upper

		recommendedRPM := demandRPM
		recommendedTPM := demandTPM
		recommendedConcur := demandConcur

		effectiveRPM := recommendedRPM
		effectiveTPM := recommendedTPM
		effectiveConcur := recommendedConcur
		source := "forecast"
		var lockID string

		if lock, ok := lockAt(locks, quota.Model, t); ok {
			// 人工锁定与预测分开维护：锁定期内有效容量以锁定值为准，
			// 普通预测不能覆盖，仅保留为参考的 recommended 字段。
			source = "lock"
			lockID = lock.ID
			effectiveRPM = lock.RPM
			effectiveTPM = lock.TPM
			effectiveConcur = lock.Concurrency
		}

		capped := false
		if effectiveRPM > quota.RPM {
			effectiveRPM = quota.RPM
			capped = true
		}
		if effectiveTPM > quota.TPM {
			effectiveTPM = quota.TPM
			capped = true
		}
		if effectiveConcur > quota.MaxConcurrency {
			effectiveConcur = quota.MaxConcurrency
			capped = true
		}

		util := maxUtilization(demandRPM, demandTPM, demandConcur,
			effectiveRPM, effectiveTPM, effectiveConcur)

		buckets = append(buckets, domain.BucketPlan{
			Time:              t,
			Model:             quota.Model,
			DemandRPM:         demandRPM,
			DemandTPM:         demandTPM,
			DemandConcur:      demandConcur,
			QuotaRPM:          quota.RPM,
			QuotaTPM:          quota.TPM,
			QuotaConcur:       quota.MaxConcurrency,
			RecommendedRPM:    recommendedRPM,
			RecommendedTPM:    recommendedTPM,
			RecommendedConcur: recommendedConcur,
			EffectiveRPM:      effectiveRPM,
			EffectiveTPM:      effectiveTPM,
			EffectiveConcur:   effectiveConcur,
			LockID:            lockID,
			CapacitySource:    source,
			CappedByQuota:     capped,
			MaxUtilization:    util,
			DegradationTier:   tierFor(tiers, util),
		})
	}

	return domain.PlanDocument{
		GeneratedAt: now,
		Model:       quota.Model,
		Horizon:     forecast.Horizon,
		Bucket:      forecast.Bucket,
		Anomalies:   forecast.Anomalies,
		Tiers:       tiers,
		Buckets:     buckets,
		LockSummary: locks,
	}
}
