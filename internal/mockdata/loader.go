package mockdata

import (
	"embed"
	"encoding/json"
	"fmt"

	"entitlementsim/internal/domain"
)

//go:embed catalog.json
var mockFS embed.FS

func Load() (domain.Catalog, error) {
	raw, err := mockFS.ReadFile("catalog.json")
	if err != nil {
		return domain.Catalog{}, fmt.Errorf("读取本地 mock 目录失败: %w", err)
	}
	var cat domain.Catalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return domain.Catalog{}, fmt.Errorf("解析 mock 目录失败: %w", err)
	}
	if err := cat.Validate(); err != nil {
		return domain.Catalog{}, err
	}
	return cat, nil
}
