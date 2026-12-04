package domain

import (
	"fmt"
	"strings"
	"time"
)

func NormalizeKind(kind string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case KindPrompt, "提示词":
		return KindPrompt, nil
	case KindTool, "工具":
		return KindTool, nil
	case KindEval, "评测":
		return KindEval, nil
	case KindApplication, "应用":
		return KindApplication, nil
	default:
		return "", fmt.Errorf("依赖类型必须是 prompt、tool、eval 或 application")
	}
}

func ValidateDate(value string) error {
	if _, err := time.Parse(time.DateOnly, value); err != nil {
		return fmt.Errorf("退役日期必须是 YYYY-MM-DD 格式: %w", err)
	}
	return nil
}

func ValidateModel(m Model) error {
	if strings.TrimSpace(m.ID) == "" {
		return fmt.Errorf("模型 ID 不能为空")
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("模型名称不能为空")
	}
	if err := ValidateDate(m.RetirementDate); err != nil {
		return err
	}
	switch m.Status {
	case ModelActive, ModelRetiring, ModelRetired:
	default:
		return fmt.Errorf("模型状态必须是 active、retiring 或 retired")
	}
	return nil
}

func ValidateDependency(d Dependency) error {
	if strings.TrimSpace(d.ID) == "" || strings.TrimSpace(d.Name) == "" {
		return fmt.Errorf("依赖 ID 和名称不能为空")
	}
	if _, err := NormalizeKind(d.Kind); err != nil {
		return err
	}
	if strings.TrimSpace(d.ModelID) == "" || strings.TrimSpace(d.TargetModelID) == "" {
		return fmt.Errorf("当前模型和目标模型不能为空")
	}
	if d.ModelID == d.TargetModelID {
		return fmt.Errorf("当前模型和目标模型不能相同")
	}
	if d.MigrationState != MigrationUnmigrated && d.MigrationState != MigrationMigrated {
		return fmt.Errorf("迁移状态必须是 unmigrated 或 migrated")
	}
	return nil
}

func UniqueCapabilities(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
