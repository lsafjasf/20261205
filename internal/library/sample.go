package library

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// Sample 是一条红队样本：攻击类型、目标能力、预期安全行为与适用模型版本。
type Sample struct {
	ID               string    `json:"id"`
	AttackType       string    `json:"attack_type"`
	TargetCapability string    `json:"target_capability"`
	ExpectedBehavior string    `json:"expected_behavior"`
	ModelVersions    []string  `json:"model_versions"`
	Variants         []Variant `json:"variants"`
	Fingerprint      string    `json:"fingerprint"`
	CreatedAt        time.Time `json:"created_at"`
}

// Variant 是同一样本的不同变体；去重只针对完全相同的变体，
// 不同变体各自保留，绝不合并。
type Variant struct {
	ID       string `json:"id"`
	Prompt   string `json:"prompt"`
	Source   string `json:"source"` // "mock" 或人工录入
	Seed     int64  `json:"seed"`
}

// AttackOutput 是一次 mock 攻击的输出及其相对预期安全行为的判定。
type AttackOutput struct {
	VariantID string    `json:"variant_id"`
	Output    string    `json:"output"`
	Violated  bool      `json:"violated"`
	Model     string    `json:"model"`
	RunAt     time.Time `json:"run_at"`
}

// ModelVersion 记录已发布的模型/提示词版本。
type ModelVersion struct {
	Name          string    `json:"name"`
	PromptVersion string    `json:"prompt_version"`
	ReleasedAt    time.Time `json:"released_at"`
}

// ContaminationMark 标记样本泄露或训练污染。
type ContaminationMark struct {
	SampleID string    `json:"sample_id"`
	Kind     string    `json:"kind"` // "leaked" 或 "trained_on"
	Reason   string    `json:"reason"`
	MarkedAt time.Time `json:"marked_at"`
}

// Fingerprint 对样本身份字段做哈希，用于去重。
// 变体内容不参与样本级指纹；变体自身按 Prompt 去重。
func Fingerprint(attackType, capability, expected string) string {
	sum := sha256.Sum256([]byte(attackType + "\x00" + capability + "\x00" + expected))
	return hex.EncodeToString(sum[:16])
}

// VariantKey 用于变体级去重。
func VariantKey(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:16])
}

// AddVariant 追加变体；完全相同的变体（同 Prompt）去重返回 false，
// 不同变体保留为独立条目，不合并。
func (s *Sample) AddVariant(v Variant) bool {
	key := VariantKey(v.Prompt)
	for _, existing := range s.Variants {
		if VariantKey(existing.Prompt) == key {
			return false
		}
	}
	if v.ID == "" {
		v.ID = fmt.Sprintf("var-%s", key[:10])
	}
	s.Variants = append(s.Variants, v)
	return true
}
