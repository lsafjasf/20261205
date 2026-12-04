package sampler

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"review-sampler/internal/model"
)

const successLabel = "success"

// StratumKey 是 失败类型 × 模型版本 × 风险等级 三维分层键。
func StratumKey(s model.Sample) string {
	failure := s.FailureType
	if s.Success || failure == "" {
		failure = successLabel
	}
	return fmt.Sprintf("%s|%s|%s", failure, s.Model, s.RiskLevel)
}

// quota 按目标比例计算某层抽样数：
//   - 非空层至少抽 1 个，失败层因此必然被覆盖，不会只抽成功案例；
//   - 上限为层内总数。
func quota(total int, ratio float64, isFailure bool) int {
	if total <= 0 {
		return 0
	}
	q := int(math.Round(float64(total) * ratio))
	if q < 1 {
		q = 1
	}
	if q > total {
		q = total
	}
	return q
}

type stratumGroup struct {
	key       string
	failure   string
	model     string
	risk      string
	isFailure bool
	samples   []model.Sample
}

func groupStrata(samples []model.Sample) []*stratumGroup {
	groups := make(map[string]*stratumGroup)
	for _, s := range samples {
		key := StratumKey(s)
		g, ok := groups[key]
		if !ok {
			failure := s.FailureType
			isFailure := !s.Success && failure != ""
			if !isFailure {
				failure = successLabel
			}
			g = &stratumGroup{
				key:       key,
				failure:   failure,
				model:     s.Model,
				risk:      s.RiskLevel,
				isFailure: isFailure,
			}
			groups[key] = g
		}
		g.samples = append(g.samples, s)
	}
	out := make([]*stratumGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].key < out[j].key })
	return out
}

// pick 在层内做确定性洗牌后取前 n 个。
func pick(rng *rand.Rand, samples []model.Sample, n int) []model.Sample {
	idx := rng.Perm(len(samples))
	out := make([]model.Sample, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, samples[idx[i]])
	}
	return out
}
