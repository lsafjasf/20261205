package service

import (
	"time"

	"retirementcalendar/internal/domain"
)

func seedState(now time.Time) domain.State {
	models := []domain.Model{
		{
			ID:             "legacy-llm-1",
			Name:           "Legacy LLM 1",
			Provider:       "LocalAI",
			Family:         "llm",
			RetirementDate: "2026-12-31",
			Status:         domain.ModelRetiring,
			Capabilities:   []string{"text.generate", "json.mode"},
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		{
			ID:             "next-llm-2",
			Name:           "Next LLM 2",
			Provider:       "LocalAI",
			Family:         "llm",
			RetirementDate: "2028-06-30",
			Status:         domain.ModelActive,
			Capabilities:   []string{"text.generate", "json.mode", "streaming"},
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		{
			ID:             "legacy-tool-1",
			Name:           "Legacy Tool Model 1",
			Provider:       "LocalAI",
			Family:         "agent",
			RetirementDate: "2027-02-28",
			Status:         domain.ModelRetiring,
			Capabilities:   []string{"tool.call", "parallel_tool_call"},
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		{
			ID:             "next-agent-3",
			Name:           "Next Agent 3",
			Provider:       "LocalAI",
			Family:         "agent",
			RetirementDate: "2028-12-31",
			Status:         domain.ModelActive,
			Capabilities:   []string{"text.generate", "tool.call", "parallel_tool_call", "json.mode"},
			Mock: &domain.MockCapabilityProfile{
				Status:              "ok",
				UnknownCapabilities: []string{"parallel_tool_call"},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:             "legacy-embed-1",
			Name:           "Legacy Embed 1",
			Provider:       "LocalAI",
			Family:         "embedding",
			RetirementDate: "2027-05-31",
			Status:         domain.ModelRetiring,
			Capabilities:   []string{"embeddings"},
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		{
			ID:             "next-embed-2",
			Name:           "Next Embed 2",
			Provider:       "LocalAI",
			Family:         "embedding",
			RetirementDate: "2029-03-31",
			Status:         domain.ModelActive,
			Capabilities:   []string{"embeddings", "rerank"},
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	}
	dependencies := []domain.Dependency{
		seedDependency("support-reply-prompt", domain.KindPrompt, "客服回复提示词", "legacy-llm-1", "next-llm-2", []string{"text.generate", "json.mode"}, now),
		seedDependency("reply-quality-eval", domain.KindEval, "回复质量评测", "legacy-llm-1", "next-llm-2", []string{"text.generate", "json.mode"}, now),
		seedDependency("image-safety-app", domain.KindApplication, "图片安全审核应用", "legacy-llm-1", "next-llm-2", []string{"text.generate", "vision"}, now),
		seedDependency("crm-tool", domain.KindTool, "CRM 查询工具", "legacy-tool-1", "next-agent-3", []string{"tool.call", "parallel_tool_call"}, now),
		seedDependency("sales-assistant-app", domain.KindApplication, "销售助手应用", "legacy-tool-1", "next-agent-3", []string{"text.generate", "tool.call", "parallel_tool_call"}, now),
		seedDependency("product-search-app", domain.KindApplication, "商品语义检索", "legacy-embed-1", "next-embed-2", []string{"embeddings"}, now),
	}
	return domain.State{
		Models:        models,
		Dependencies:  dependencies,
		Batches:       []domain.Batch{},
		SnapshotIndex: []domain.SnapshotRef{},
		UpdatedAt:     now,
	}
}

func seedDependency(id, kind, name, modelID, targetModelID string, capabilities []string, now time.Time) domain.Dependency {
	return domain.Dependency{
		ID:                   id,
		Kind:                 kind,
		Name:                 name,
		ModelID:              modelID,
		TargetModelID:        targetModelID,
		RequiredCapabilities: capabilities,
		MigrationState:       domain.MigrationUnmigrated,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
}
