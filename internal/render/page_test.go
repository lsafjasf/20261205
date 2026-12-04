package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"toolpolicy/internal/mock"
	"toolpolicy/internal/model"
	"toolpolicy/internal/runner"
	"toolpolicy/internal/store"
)

func TestPolicyPageIsResultDerivedAndSafe(t *testing.T) {
	rules, samples, responses := loadRenderInputs(t)
	evaluation, err := runner.Run(runner.Request{
		Rules:     rules,
		Samples:   samples,
		Responses: responses,
		Now:       time.Date(2026, 12, 4, 19, 21, 59, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "security-policy.html")
	if err := WritePolicyPage(path, evaluation.Evaluation); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	if strings.Contains(page, samples.Cases[5].Parameters["api_key"]) {
		t.Fatal("page contains the protected value")
	}
	for _, want := range []string{
		"工具安全策略评测",
		"restricted",
		"quarantined",
		"degraded",
		"docs.read",
		"profile.update",
		"repo.write",
		"ticket.create",
		"不会渲染工具原始回包或敏感参数值",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("page missing %q", want)
		}
	}
}

func loadRenderInputs(t *testing.T) (model.RuleSet, model.SampleSet, model.ResponseSet) {
	t.Helper()
	var rules model.RuleSet
	if err := store.ReadJSON("../../config/rules.json", &rules); err != nil {
		t.Fatal(err)
	}
	samples, err := mock.LoadSamples("../../mock/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	responses, err := mock.LoadResponses("../../mock/responses.json")
	if err != nil {
		t.Fatal(err)
	}
	return rules, samples, responses
}
