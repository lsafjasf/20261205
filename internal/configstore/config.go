// Package configstore 负责版本化路由配置的加载、校验、原子落盘与热更新监听。
// 仅使用 Go 1.24 标准库。
package configstore

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"modelpanel/internal/domain"
)

//go:embed seed_routing.json
var seedFS embed.FS

// SeedConfigBytes 返回随程序发布的基线配置（cfg-20261205-001）原文。
func SeedConfigBytes() []byte {
	raw, err := seedFS.ReadFile("seed_routing.json")
	if err != nil {
		panic(fmt.Sprintf("读取内嵌种子配置失败: %v", err))
	}
	return raw
}

// SeedConfig 解析并校验内嵌基线配置。
func SeedConfig() (domain.Config, error) {
	return ParseConfig(SeedConfigBytes())
}

// ParseConfig 解析配置 JSON 并做完整校验。
func ParseConfig(raw []byte) (domain.Config, error) {
	var cfg domain.Config
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&cfg); err != nil {
		return domain.Config{}, fmt.Errorf("配置 JSON 解析失败: %w", err)
	}
	if err := Validate(cfg); err != nil {
		return domain.Config{}, err
	}
	return cfg, nil
}

// LoadFile 从路径加载配置。
func LoadFile(path string) (domain.Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return domain.Config{}, fmt.Errorf("读取配置文件 %s: %w", path, err)
	}
	return ParseConfig(raw)
}

// Validate 校验配置完整性与边界引用一致性。
func Validate(cfg domain.Config) error {
	var problems []string
	if strings.TrimSpace(cfg.Version) == "" {
		problems = append(problems, "version 不能为空")
	}
	if cfg.SchemaVersion < 1 {
		problems = append(problems, "schema_version 必须 >= 1")
	}
	if len(cfg.Roles) == 0 {
		problems = append(problems, "roles 不能为空")
	}
	for _, id := range cfg.RoleOrder {
		if _, ok := cfg.Roles[id]; !ok {
			problems = append(problems, fmt.Sprintf("role_order 引用了不存在的角色 %q", id))
		}
	}
	if cfg.Budget.DefaultRequestMaxUSD < 0 || cfg.Budget.TenantDailyMaxUSD < 0 {
		problems = append(problems, "预算不能为负数")
	}
	if len(cfg.Models) == 0 {
		problems = append(problems, "models 至少需要一个候选模型")
	}
	modelIDs := map[string]bool{}
	for i, m := range cfg.Models {
		where := fmt.Sprintf("models[%d](%s)", i, m.ID)
		if strings.TrimSpace(m.ID) == "" {
			problems = append(problems, where+" 缺少 id")
			continue
		}
		if modelIDs[m.ID] {
			problems = append(problems, "模型 id 重复: "+m.ID)
		}
		modelIDs[m.ID] = true
		if _, ok := cfg.Roles[m.MinRole]; !ok {
			problems = append(problems, fmt.Sprintf("%s 的 min_role %q 不在 roles 中", where, m.MinRole))
		}
		if domain.SafetyRank(m.SafetyTier) == 0 {
			problems = append(problems, fmt.Sprintf("%s 的 safety_tier %q 非法", where, m.SafetyTier))
		}
		if m.Price.InputPer1M < 0 || m.Price.OutputPer1M < 0 {
			problems = append(problems, fmt.Sprintf("%s 单价不能为负", where))
		}
		if m.Mock.TokensPerRune <= 0 {
			problems = append(problems, fmt.Sprintf("%s 的 mock.tokens_per_rune 必须为正", where))
		}
		if m.Mock.OutputTokens <= 0 {
			problems = append(problems, fmt.Sprintf("%s 的 mock.default_output_tokens 必须为正", where))
		}
	}
	ruleIDs := map[string]bool{}
	for _, r := range cfg.Rules {
		if r.ID == "" {
			problems = append(problems, "存在缺少 id 的规则")
			continue
		}
		if ruleIDs[r.ID] {
			problems = append(problems, "规则 id 重复: "+r.ID)
		}
		ruleIDs[r.ID] = true
		switch r.Kind {
		case domain.RuleKindBoundary, domain.RuleKindBudget, domain.RuleKindDegradation, domain.RuleKindPolicy:
		default:
			problems = append(problems, fmt.Sprintf("规则 %s 的 kind %q 非法", r.ID, r.Kind))
		}
	}
	if domain.SafetyRank(cfg.Safety.RequireSafetyTierForSensitive) == 0 {
		problems = append(problems, "safety.require_safety_tier_for_sensitive 非法")
	}
	for _, id := range cfg.DegradationChain {
		if !modelIDs[id] {
			problems = append(problems, "degradation_chain 引用了不存在的模型 "+id)
		}
	}
	if len(problems) > 0 {
		return errors.New("配置校验失败：\n  - " + strings.Join(problems, "\n  - "))
	}
	return nil
}

// WriteFile 把配置以缩进 JSON 原子写入 path（同目录临时文件 + rename）。
func WriteFile(path string, cfg domain.Config) error {
	if err := Validate(cfg); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("配置序列化失败: %w", err)
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".routing-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时配置失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("写临时配置失败: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时配置失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("原子替换配置失败: %w", err)
	}
	return nil
}

// CanonicalJSON 返回配置的规范化缩进 JSON（用于快照与比较）。
func CanonicalJSON(cfg domain.Config) ([]byte, error) {
	return json.MarshalIndent(cfg, "", "  ")
}

// SortedModelIDs 返回按优先级降序、ID 升序排列的模型 ID，便于稳定展示。
func SortedModelIDs(cfg domain.Config) []string {
	ids := make([]string, 0, len(cfg.Models))
	for _, m := range cfg.Models {
		ids = append(ids, m.ID)
	}
	sort.SliceStable(ids, func(i, j int) bool {
		mi, _ := domain.FindModel(cfg, ids[i])
		mj, _ := domain.FindModel(cfg, ids[j])
		if mi.Priority != mj.Priority {
			return mi.Priority > mj.Priority
		}
		return ids[i] < ids[j]
	})
	return ids
}
