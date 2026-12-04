package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"healthpage/internal/curve"
	"healthpage/internal/routing"
)

// TestShippedJSONSeedsAreValid 校验仓库内 data/ 下的 JSON 种子与代码结构一致，
// 确保从仓库根目录直接 go run 时能正确加载“由 JSON 文件维护”的曲线与路由。
func TestShippedJSONSeedsAreValid(t *testing.T) {
	root := filepath.Join("..", "..")

	routeRaw, err := os.ReadFile(filepath.Join(root, "data", "routing.json"))
	if err != nil {
		t.Fatalf("读取 data/routing.json: %v", err)
	}
	var cfg routing.Config
	if err := json.Unmarshal(routeRaw, &cfg); err != nil {
		t.Fatalf("data/routing.json 结构不合法: %v", err)
	}
	if len(cfg.Stages) != 4 || cfg.Stages[3].Percent != 100 {
		t.Fatalf("放量阶段配置异常: %+v", cfg.Stages)
	}
	if len(cfg.Endpoints) != 2 || cfg.Endpoints[0].ID != "candidate" || cfg.Endpoints[1].ID != "stable" {
		t.Fatalf("路由端点配置异常: %+v", cfg.Endpoints)
	}
	if cfg.Ramp.TrafficPercent != 0 || cfg.Ramp.Phase != "idle" {
		t.Fatalf("初始放量状态应为 0/idle，实际 %d/%s", cfg.Ramp.TrafficPercent, cfg.Ramp.Phase)
	}

	curveRaw, err := os.ReadFile(filepath.Join(root, "data", "recovery_curve.json"))
	if err != nil {
		t.Fatalf("读取 data/recovery_curve.json: %v", err)
	}
	var doc curve.Document
	if err := json.Unmarshal(curveRaw, &doc); err != nil {
		t.Fatalf("data/recovery_curve.json 结构不合法: %v", err)
	}
	if doc.Points == nil || doc.Events == nil {
		t.Fatal("曲线种子的 points/events 应为空数组而非 null")
	}
}
