package validate_test

import (
	"strings"
	"testing"

	"github.com/lsafjasf/driftguard/internal/model"
	"github.com/lsafjasf/driftguard/internal/seed"
	"github.com/lsafjasf/driftguard/internal/validate"
)

func TestSeedConfigsPassStandardLibraryValidation(t *testing.T) {
	if issues := validate.ValidateConfig(seed.Baseline().Config); validate.HasErrors(issues) {
		t.Fatalf("批准基线配置应当通过校验: %+v", issues)
	}
	actual := seed.Actual()
	if issues := validate.ValidateActual(*actual); validate.HasErrors(issues) {
		t.Fatalf("含手工改动的实际配置也必须结构合法（漂移由比对发现）: %+v", issues)
	}
}

func TestValidateRejectsBadRouteAndMissingModelRef(t *testing.T) {
	cfg := seed.Baseline().Config
	cfg.Routes[0].Upstream = "ftp://not-http"
	cfg.Routes[0].ModelID = "model-does-not-exist"
	cfg.Routes[1].Path = "relative/path"
	issues := validate.ValidateConfig(cfg)
	codes := map[string]bool{}
	for _, issue := range issues {
		if issue.Level == "error" {
			codes[issue.Code] = true
		}
	}
	for _, want := range []string{"route.upstream", "route.model-missing", "route.path"} {
		if !codes[want] {
			t.Errorf("期望校验错误 %s，实际错误集合 %v", want, codes)
		}
	}
}

func TestValidateRejectsHighRiskToolWithoutApproval(t *testing.T) {
	cfg := seed.Baseline().Config
	for i := range cfg.ToolPermissions {
		if cfg.ToolPermissions[i].ToolName == "shell_exec" {
			cfg.ToolPermissions[i].Allowed = true
			cfg.ToolPermissions[i].Scopes = []string{"execute"}
			cfg.ToolPermissions[i].RequireApproval = false
		}
	}
	issues := validate.ValidateConfig(cfg)
	found := false
	for _, issue := range issues {
		if issue.Code == "tool.high-risk-no-approval" {
			found = true
		}
	}
	if !found {
		t.Fatalf("高风险工具被允许但未要求审批应报错: %+v", issues)
	}
}

func TestValidateRejectsBadPromptTemplateAndScope(t *testing.T) {
	cfg := seed.Baseline().Config
	cfg.Prompts[0].Template = "未闭合模板 {{.question"
	cfg.ToolPermissions[0].Scopes = []string{"read", "superuser"}
	issues := validate.ValidateConfig(cfg)
	codes := map[string]bool{}
	for _, issue := range issues {
		codes[issue.Code] = true
	}
	if !codes["prompt.template-syntax"] {
		t.Errorf("期望 prompt.template-syntax，得到 %+v", issues)
	}
	if !codes["tool.scope"] {
		t.Errorf("期望 tool.scope，得到 %+v", issues)
	}
}

func TestDecodeStrictRejectsUnknownFieldsAndTrailingJSON(t *testing.T) {
	payload := `{"tenantId":"acme","routes":[],"prompts":[],"models":[],"toolPermissions":[],"unknownField":true}`
	var cfg model.Config
	err := validate.DecodeStrict(strings.NewReader(payload), &cfg)
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("未知字段应被严格解码拒绝，got %v", err)
	}

	trailing := `{"tenantId":"acme","routes":[],"prompts":[],"models":[],"toolPermissions":[]} {"x":1}`
	err = validate.DecodeStrict(strings.NewReader(trailing), &cfg)
	if err == nil {
		t.Fatal("多文档 JSON 应被拒绝")
	}
}
