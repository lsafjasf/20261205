package sampler

import (
	"fmt"
	"math/rand"
	"sort"
	"time"

	"review-sampler/internal/model"
)

// Select 对候选样本先去重再按 失败类型×模型版本×风险等级 分层抽样。
// 非空失败层至少抽 1 个，保证失败案例被覆盖；返回完整采样报告。
func Select(candidates []model.Sample, ratio float64, seed int64) (
	[]model.Sample, []model.Sample, model.Report,
) {
	rng := rand.New(rand.NewSource(seed))

	deduped, merges := MergeDedup(candidates)
	groups := groupStrata(deduped)

	report := model.Report{
		GeneratedAt:     time.Now().UTC(),
		Seed:            seed,
		TargetRatio:     ratio,
		CandidateCount:  len(candidates),
		AfterMergeCount: len(deduped),
		Merges:          merges,
		SampledIDs:      []string{},
		Strata:          []model.StratumStat{},
		Gaps:            []model.Gap{},
		MissingStrata:   []string{},
		PartialStrata:   []string{},
		ExpectedStrata:  expectedStrata(deduped),
	}

	sampledSet := make(map[string]bool)
	var sampled, all []model.Sample

	for _, g := range groups {
		n := quota(len(g.samples), ratio, g.isFailure)
		chosen := pick(rng, g.samples, n)
		chosenIDs := make(map[string]bool, n)
		for _, s := range chosen {
			chosenIDs[s.ID] = true
		}

		stat := model.StratumStat{
			FailureType: g.failure,
			Model:       g.model,
			RiskLevel:   g.risk,
			Total:       len(g.samples),
			Sampled:     n,
			Ratio:       float64(n) / float64(len(g.samples)),
		}
		report.Strata = append(report.Strata, stat)

		for i := range g.samples {
			s := g.samples[i]
			if chosenIDs[s.ID] {
				s.Status = model.StatusPending
				report.SampledIDs = append(report.SampledIDs, s.ID)
				sampledSet[s.ID] = true
				sampled = append(sampled, s)
			} else {
				s.Status = model.StatusUnsampled
			}
			s.UpdatedAt = report.GeneratedAt
			all = append(all, s)
		}

		if n < len(g.samples) {
			gap := model.Gap{
				FailureType: g.failure,
				Model:       g.model,
				RiskLevel:   g.risk,
				Total:       len(g.samples),
				Sampled:     n,
				Coverage:    float64(n) / float64(len(g.samples)),
				Kind:        "partial_coverage",
				Detail: fmt.Sprintf(
					"层内仅覆盖 %d/%d，%d 个样本未抽中",
					n, len(g.samples), len(g.samples)-n),
			}
			report.Gaps = append(report.Gaps, gap)
			report.PartialStrata = append(report.PartialStrata, g.key)
		}

		if g.isFailure {
			report.FailureTotal += len(g.samples)
			report.FailureSampled += n
		} else {
			report.SuccessTotal += len(g.samples)
			report.SuccessSampled += n
		}
	}

	for _, key := range report.ExpectedStrata {
		if !hasStratum(groups, key) {
			report.MissingStrata = append(report.MissingStrata, key)
			failure, m, risk := splitKey(key)
			report.Gaps = append(report.Gaps, model.Gap{
				FailureType: failure,
				Model:       m,
				RiskLevel:   risk,
				Kind:        "missing_stratum",
				Detail:      "候选样本中不存在该分层，无法覆盖",
			})
		}
	}

	report.SampledCount = len(sampled)
	if report.AfterMergeCount > 0 {
		report.OverallRatio = float64(len(sampled)) / float64(report.AfterMergeCount)
	}
	if report.FailureTotal > 0 {
		report.FailureRatio = float64(report.FailureSampled) /
			float64(report.FailureTotal)
	}
	if report.SuccessTotal > 0 {
		report.SuccessRatio = float64(report.SuccessSampled) /
			float64(report.SuccessTotal)
	}
	sort.Strings(report.SampledIDs)
	sort.Strings(report.MissingStrata)
	sort.Strings(report.PartialStrata)
	sort.Slice(report.Gaps, func(i, j int) bool {
		return gapKey(report.Gaps[i]) < gapKey(report.Gaps[j])
	})

	_ = sampledSet
	return sampled, all, report
}

// expectedStrata 基于候选中观测到的组合证据推导“本应存在”的分层：
//   - 某失败类型出现在模型 M 上、风险等级 R 也出现在模型 M 上，
//     则 (失败类型, M, R) 视为期望分层；
//   - 失败类型 F 与风险 R 曾在任意样本共同出现，且模型 M 上存在 F，
//     则 (F, M, R) 同样视为期望分层。
//
// 这样缺口反映真实覆盖盲区，而不是无意义的全量笛卡尔积。
func expectedStrata(samples []model.Sample) []string {
	type key struct{ f, m, r string }
	expected := map[key]bool{}

	failureModels := map[string]map[string]bool{}
	modelRisks := map[string]map[string]bool{}
	failureRisks := map[string]map[string]bool{}
	for _, s := range samples {
		if s.Success || s.FailureType == "" {
			continue
		}
		if failureModels[s.FailureType] == nil {
			failureModels[s.FailureType] = map[string]bool{}
		}
		failureModels[s.FailureType][s.Model] = true
		if modelRisks[s.Model] == nil {
			modelRisks[s.Model] = map[string]bool{}
		}
		modelRisks[s.Model][s.RiskLevel] = true
		if failureRisks[s.FailureType] == nil {
			failureRisks[s.FailureType] = map[string]bool{}
		}
		failureRisks[s.FailureType][s.RiskLevel] = true
	}

	for f, models := range failureModels {
		for m := range models {
			for r := range modelRisks[m] {
				expected[key{f, m, r}] = true
			}
			for r := range failureRisks[f] {
				expected[key{f, m, r}] = true
			}
		}
	}

	keys := make([]string, 0, len(expected))
	for k := range expected {
		keys = append(keys, fmt.Sprintf("%s|%s|%s", k.f, k.m, k.r))
	}
	sort.Strings(keys)
	return keys
}

func hasStratum(groups []*stratumGroup, key string) bool {
	for _, g := range groups {
		if g.key == key {
			return true
		}
	}
	return false
}

func splitKey(key string) (failure, modelVersion, risk string) {
	var parts [3]string
	start, idx := 0, 0
	for i := 0; i < len(key) && idx < 3; i++ {
		if key[i] == '|' {
			parts[idx] = key[start:i]
			idx++
			start = i + 1
		}
	}
	parts[2] = key[start:]
	return parts[0], parts[1], parts[2]
}

func gapKey(g model.Gap) string {
	return fmt.Sprintf("%s|%s|%s", g.FailureType, g.Model, g.RiskLevel)
}
