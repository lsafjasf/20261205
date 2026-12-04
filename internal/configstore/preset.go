package configstore

import (
	"fmt"
	"time"

	"modelpanel/internal/domain"
)

// PresetNameV2Healthy 是演示“配置变化后新请求显示新理由”的内置变更：
// 移除 aurora-pro 的预置 mock 故障，表示上游恢复，主候选重新直连。
const PresetNameV2Healthy = "v2-healthy"

// PresetNames 列出面板/CLI 可应用的内置配置变更。
func PresetNames() []string { return []string{PresetNameV2Healthy} }

// ApplyPreset 在 cfg 的副本上应用命名预设，返回新配置、变更键与摘要。
// version/revision/updatedAt 由调用方（Service）按版本日志分配后传入，
// 保证每次显式变更都产生可回读的新版本记录。
func ApplyPreset(cfg domain.Config, name, version string, revision int, at time.Time) (domain.Config, []string, string, error) {
	next := cloneConfig(cfg)
	switch name {
	case PresetNameV2Healthy:
		changed := []string{}
		for i := range next.Models {
			if next.Models[i].ID == "aurora-pro" && next.Models[i].Fault != nil {
				next.Models[i].Fault = nil
				changed = append(changed, "models[aurora-pro].fault")
			}
		}
		// 同时把默认请求预算上调，便于观察预算字段随配置变化。
		if next.Budget.DefaultRequestMaxUSD < 0.10 {
			next.Budget.DefaultRequestMaxUSD = 0.10
			changed = append(changed, "budget.default_request_max_cost_usd")
		}
		next.Version = version
		next.Revision = revision
		next.UpdatedAt = at.Format(time.RFC3339)
		next.Source = "api-preset"
		summary := "配置变更（预设 v2-healthy）：aurora-pro 的 mock 故障已移除（上游恢复），默认请求预算上调至 0.10 美元；新请求将按新配置重新计算路由理由。"
		return next, changed, summary, nil
	default:
		return domain.Config{}, nil, "", fmt.Errorf("未知配置预设 %q，可选: %v", name, PresetNames())
	}
}

// cloneConfig 深拷贝配置（切片与指针字段逐一复制），避免预设修改污染当前配置。
func cloneConfig(cfg domain.Config) domain.Config {
	next := cfg
	next.RoleOrder = append([]string(nil), cfg.RoleOrder...)
	next.Roles = make(map[string]domain.Role, len(cfg.Roles))
	for k, v := range cfg.Roles {
		next.Roles[k] = v
	}
	next.Models = make([]domain.Model, len(cfg.Models))
	for i, m := range cfg.Models {
		cm := m
		cm.Tags = append([]string(nil), m.Tags...)
		if m.Fault != nil {
			f := *m.Fault
			cm.Fault = &f
		}
		next.Models[i] = cm
	}
	next.Rules = append([]domain.Rule(nil), cfg.Rules...)
	next.Safety.SensitiveKeywords = append([]string(nil), cfg.Safety.SensitiveKeywords...)
	next.DegradationChain = append([]string(nil), cfg.DegradationChain...)
	return next
}

// NextVersionID 依据已有版本记录生成下一个版本号 cfg-YYYYMMDD-NNN。
func NextVersionID(versions []domain.ConfigVersionRecord, at time.Time) string {
	prefix := "cfg-" + at.Format("20060102") + "-"
	seq := 1
	for _, v := range versions {
		var n int
		if _, err := fmt.Sscanf(v.Version, prefix+"%d", &n); err == nil && n >= seq {
			seq = n + 1
		}
	}
	return fmt.Sprintf("%s%03d", prefix, seq)
}

// NextRevision 返回历史最大修订号 + 1。
func NextRevision(versions []domain.ConfigVersionRecord, current domain.Config) int {
	rev := current.Revision
	for _, v := range versions {
		if v.Revision > rev {
			rev = v.Revision
		}
	}
	return rev + 1
}
