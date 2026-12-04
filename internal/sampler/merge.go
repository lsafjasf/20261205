package sampler

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"

	"review-sampler/internal/model"
)

// Fingerprint 基于内容与分层维度生成去重指纹。
// 同一 prompt/output/模型/失败类型/风险等级的样本视为重复。
func Fingerprint(s model.Sample) string {
	h := sha256.New()
	parts := []string{s.Prompt, s.Output, s.Model, s.FailureType, s.RiskLevel}
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// MergeDedup 按指纹合并重复样本：保留首次出现的样本，
// 其余样本的 ID 记录到 MergedIDs，并返回合并明细。
func MergeDedup(samples []model.Sample) ([]model.Sample, []model.MergeInfo) {
	order := make([]string, 0, len(samples))
	groups := make(map[string]*model.Sample, len(samples))
	infos := make([]model.MergeInfo, 0)

	for i := range samples {
		s := samples[i]
		fp := s.Fingerprint
		if fp == "" {
			fp = Fingerprint(s)
		}
		s.Fingerprint = fp
		if kept, ok := groups[fp]; ok {
			kept.MergedIDs = append(kept.MergedIDs, s.ID)
			continue
		}
		groups[fp] = &s
		order = append(order, fp)
	}

	merged := make([]model.Sample, 0, len(order))
	for _, fp := range order {
		kept := groups[fp]
		merged = append(merged, *kept)
		if len(kept.MergedIDs) > 0 {
			infos = append(infos, model.MergeInfo{
				KeptID:      kept.ID,
				Fingerprint: fp,
				DroppedIDs:  append([]string(nil), kept.MergedIDs...),
				Count:       len(kept.MergedIDs) + 1,
			})
		}
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].KeptID < infos[j].KeptID })
	return merged, infos
}
