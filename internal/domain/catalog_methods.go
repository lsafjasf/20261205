package domain

import "fmt"

func (c Catalog) Validate() error {
	if len(c.Plans) == 0 {
		return fmt.Errorf("mock 目录缺少套餐定义")
	}
	if len(c.Models) == 0 {
		return fmt.Errorf("mock 目录缺少模型定义")
	}
	planIDs := map[string]bool{}
	for _, plan := range c.Plans {
		if planIDs[plan.ID] {
			return fmt.Errorf("套餐 ID 重复: %s", plan.ID)
		}
		planIDs[plan.ID] = true
	}
	modelIDs := map[string]bool{}
	for _, model := range c.Models {
		modelIDs[model.ID] = true
	}
	for _, plan := range c.Plans {
		for _, modelID := range plan.Models {
			if !modelIDs[modelID] {
				return fmt.Errorf("套餐 %s 引用了不存在的模型 %s", plan.ID, modelID)
			}
		}
	}
	toolIDs := map[string]bool{}
	for _, tool := range c.Tools {
		toolIDs[tool.ID] = true
	}
	for _, model := range c.Models {
		for _, toolID := range model.SupportedTools {
			if !toolIDs[toolID] {
				return fmt.Errorf("模型 %s 引用了不存在的工具 %s", model.ID, toolID)
			}
		}
	}
	return nil
}

func (c Catalog) Plan(id string) (Plan, error) {
	for _, plan := range c.Plans {
		if plan.ID == id {
			return plan, nil
		}
	}
	return Plan{}, fmt.Errorf("套餐不存在: %s", id)
}

func (c Catalog) Model(id string) (ModelInfo, error) {
	for _, model := range c.Models {
		if model.ID == id {
			return model, nil
		}
	}
	return ModelInfo{}, fmt.Errorf("模型不存在: %s", id)
}

func (c Catalog) ToolName(id string) string {
	for _, tool := range c.Tools {
		if tool.ID == id {
			return tool.Name
		}
	}
	return id
}
