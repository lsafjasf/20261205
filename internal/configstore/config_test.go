package configstore_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"modelpanel/internal/configstore"
	"modelpanel/internal/domain"
)

func TestSeedConfigValidAndComplete(t *testing.T) {
	cfg, err := configstore.SeedConfig()
	if err != nil {
		t.Fatalf("种子配置校验失败: %v", err)
	}
	if cfg.Version != "cfg-20261205-001" || len(cfg.Models) != 5 || len(cfg.Rules) != 5 {
		t.Fatalf("种子配置内容不符: version=%s models=%d rules=%d", cfg.Version, len(cfg.Models), len(cfg.Rules))
	}
	pro, ok := domain.FindModel(cfg, "aurora-pro")
	if !ok || pro.Fault == nil || pro.Fault.HTTPStatus != 503 {
		t.Fatalf("种子主模型应预置 503 故障: %+v", pro.Fault)
	}
}

func TestManagerReloadDetectsExternalChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "routing.json")
	if err := os.WriteFile(path, configstore.SeedConfigBytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr, err := configstore.NewManager(path)
	if err != nil {
		t.Fatal(err)
	}
	original := mgr.Checksum()

	// 外部把配置改成 v2（移除故障并换版本号）。
	cfg := mgr.Config()
	next, _, _, err := configstore.ApplyPreset(cfg, configstore.PresetNameV2Healthy, "cfg-test-002", 2, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := configstore.WriteFile(path, next); err != nil {
		t.Fatal(err)
	}
	_, changed, err := mgr.Reload()
	if err != nil {
		t.Fatal(err)
	}
	if !changed || mgr.Checksum() == original {
		t.Fatalf("外部修改后 Reload 应检测到变化")
	}
	if mgr.Config().Version != "cfg-test-002" {
		t.Fatalf("热重载后版本应为 cfg-test-002，实际 %s", mgr.Config().Version)
	}

	// 写坏的配置不应替换当前可用配置。
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := mgr.Reload(); err == nil {
		t.Fatalf("坏配置应返回错误")
	}
	if mgr.Config().Version != "cfg-test-002" {
		t.Fatalf("坏配置时应保留上一份可用配置")
	}
}

func TestValidateRejectsBadReferences(t *testing.T) {
	cfg, _ := configstore.SeedConfig()
	cfg.Models[0].MinRole = "ceo"
	if err := configstore.Validate(cfg); err == nil {
		t.Fatalf("min_role 引用不存在角色应校验失败")
	}
	cfg2, _ := configstore.SeedConfig()
	cfg2.DegradationChain = []string{"ghost-model"}
	if err := configstore.Validate(cfg2); err == nil {
		t.Fatalf("降级链引用不存在模型应校验失败")
	}
}

func TestNextVersionIDSequence(t *testing.T) {
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	versions := []domain.ConfigVersionRecord{{Version: "cfg-20261205-001"}, {Version: "cfg-20261205-002"}}
	if got := configstore.NextVersionID(versions, at); got != "cfg-20261205-003" {
		t.Fatalf("版本号序列错误: %s", got)
	}
}
