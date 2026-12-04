// Package hash 提供跨进程稳定的实验分流哈希。
//
// 设计说明：hash/maphash（Go 1.24 标准库）的 Seed 由运行时随机生成且
// 不可序列化，同一用户在不同进程/重启后会得到不同桶号，无法满足
// “稳定分流、属性变化不换组”的要求。因此这里同样使用 Go 1.24 标准库
// 的 hash/fnv（FNV-1a 64 位）：它对固定输入产生确定性输出，零依赖、
// 可离线复算，适合实验分桶。
package hash

import (
	"errors"
	"fmt"
	"hash/fnv"

	"experiment-split/internal/experiment"
)

const (
	// BucketCount 固定为 100 个桶，与分组的百分比权重对应。
	BucketCount = 100
	algorithm   = "FNV-1a-64 (hash/fnv, Go 1.24 stdlib)"
)

// Bucket 用实验盐值 + 用户稳定身份键计算 0-99 的确定桶号。
// 用户属性不参与计算，所以属性变化不会改变桶号。
func Bucket(salt, identityKey string) (int, experiment.HashBasis, error) {
	if identityKey == "" {
		return 0, experiment.HashBasis{}, errors.New("identity key must not be empty")
	}
	input := salt + ":" + identityKey
	h := fnv.New64a()
	if _, err := h.Write([]byte(input)); err != nil {
		return 0, experiment.HashBasis{}, fmt.Errorf("stable hash write: %w", err)
	}
	bucket := int(h.Sum64() % BucketCount)
	basis := experiment.HashBasis{
		Algorithm:   algorithm,
		Salt:        salt,
		HashInput:   input,
		IdentityKey: identityKey,
		Buckets:     BucketCount,
	}
	return bucket, basis, nil
}

// PickGroup 按分组归一化权重把桶号映射到具体分组。
// groups 的 Rollout 之和必须为 100，且按顺序占据连续桶区间。
func PickGroup(groups []experiment.Group, bucket int) (string, error) {
	if bucket < 0 || bucket >= BucketCount {
		return "", fmt.Errorf("bucket %d out of range [0,%d)", bucket, BucketCount)
	}
	total := 0
	for _, group := range groups {
		total += group.Rollout
	}
	if total != BucketCount {
		return "", fmt.Errorf("group rollouts must sum to %d, got %d", BucketCount, total)
	}
	cursor := 0
	for _, group := range groups {
		if bucket < cursor+group.Rollout {
			return group.Name, nil
		}
		cursor += group.Rollout
	}
	return "", errors.New("no group matched bucket")
}
