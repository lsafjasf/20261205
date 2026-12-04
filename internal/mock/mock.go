package mock

import (
	"fmt"
	"math/rand/v2"
	"time"

	"retention-sim/internal/retention"
)

type Tenant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type User struct {
	ID       string `json:"id"`
	TenantID string `json:"tenant_id"`
	Name     string `json:"name"`
}

type Feature struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Dataset struct {
	GeneratedAt   time.Time            `json:"generated_at"`
	ReferenceTime time.Time            `json:"reference_time"`
	Tenants       []Tenant             `json:"tenants"`
	Users         []User               `json:"users"`
	Features      []Feature            `json:"features"`
	Policy        retention.Policy     `json:"policy"`
	Artifacts     []retention.Artifact `json:"artifacts"`
}

var (
	tenants = []Tenant{
		{ID: "acme", Name: "Acme 客户成功"},
		{ID: "globex", Name: "Globex 全球支持"},
		{ID: "initech", Name: "Initech 合规团队"},
	}
	users = []User{
		{ID: "u-1001", TenantID: "acme", Name: "张岚"},
		{ID: "u-1002", TenantID: "acme", Name: "李澄"},
		{ID: "u-2001", TenantID: "globex", Name: "Maya Chen"},
		{ID: "u-2002", TenantID: "globex", Name: "Noah Williams"},
		{ID: "u-3001", TenantID: "initech", Name: "Priya Shah"},
		{ID: "u-3002", TenantID: "initech", Name: "Owen Park"},
	}
	features = []Feature{
		{ID: "support-assistant", Name: "客服助手"},
		{ID: "sales-copilot", Name: "销售 Copilot"},
		{ID: "doc-insight", Name: "文档洞察"},
		{ID: "compliance-review", Name: "合规复核"},
	}
)

func Build(reference time.Time) Dataset {
	reference = reference.UTC().Truncate(time.Minute)
	rng := rand.New(rand.NewPCG(0x20261205, 0x0024))
	artifactKinds := []retention.Kind{
		retention.KindPrompt,
		retention.KindAttachment,
		retention.KindSummary,
	}
	prefixes := map[retention.Kind]string{
		retention.KindPrompt:     "prm",
		retention.KindAttachment: "att",
		retention.KindSummary:    "sum",
	}
	labels := map[retention.Kind][]string{
		retention.KindPrompt: {
			"退款政策询问", "账单争议摘要", "账号恢复请求",
		},
		retention.KindAttachment: {
			"脱敏账单.pdf", "运行日志摘录", "截图元数据",
		},
		retention.KindSummary: {
			"升级摘要", "情绪趋势摘要", "合规事件摘要",
		},
	}
	offsets := []time.Duration{
		2 * time.Hour, 8 * time.Hour, 20 * time.Hour, 36 * time.Hour,
		72 * time.Hour, 120 * time.Hour, 168 * time.Hour, 240 * time.Hour,
		336 * time.Hour,
	}

	artifacts := make([]retention.Artifact, 0, len(users)*len(features)*len(artifactKinds))
	index := 0
	for _, user := range users {
		for _, feature := range features {
			for _, kind := range artifactKinds {
				offset := offsets[(index*3+kindIndex(kind))%len(offsets)]
				labelSet := labels[kind]
				artifacts = append(artifacts, retention.Artifact{
					ID:        fmt.Sprintf("%s-%s-%s", prefixes[kind], user.ID, feature.ID),
					TenantID:  user.TenantID,
					UserID:    user.ID,
					FeatureID: feature.ID,
					Kind:      kind,
					CreatedAt: reference.Add(-offset),
					SizeBytes: 4096 + rng.Int64N(196608),
					Label:     labelSet[(index+kindIndex(kind))%len(labelSet)],
				})
				index++
			}
		}
	}

	return Dataset{
		GeneratedAt:   reference,
		ReferenceTime: reference,
		Tenants:       append([]Tenant(nil), tenants...),
		Users:         append([]User(nil), users...),
		Features:      append([]Feature(nil), features...),
		Policy:        baselinePolicy(reference),
		Artifacts:     artifacts,
	}
}

func NewState(dataset Dataset) *retention.State {
	return &retention.State{
		SchemaVersion: retention.SchemaVersion,
		SeededAt:      dataset.GeneratedAt,
		UpdatedAt:     dataset.GeneratedAt,
		Policy:        dataset.Policy.Clone(),
		Artifacts:     append([]retention.Artifact(nil), dataset.Artifacts...),
	}
}

func kindIndex(kind retention.Kind) int {
	switch kind {
	case retention.KindPrompt:
		return 0
	case retention.KindAttachment:
		return 1
	case retention.KindSummary:
		return 2
	default:
		return 0
	}
}

func baselinePolicy(at time.Time) retention.Policy {
	return retention.Policy{
		Revision:  1,
		UpdatedAt: at.UTC(),
		Reason:    "baseline mock policy",
		Defaults: retention.Rules{
			Prompt:     retention.SpanOf(336 * time.Hour),
			Attachment: retention.SpanOf(168 * time.Hour),
			Summary:    retention.SpanOf(720 * time.Hour),
			Recovery:   retention.SpanOf(72 * time.Hour),
		},
		Features: map[string]retention.Rules{
			"support-assistant": {
				Prompt:     retention.SpanOf(168 * time.Hour),
				Attachment: retention.SpanOf(72 * time.Hour),
				Summary:    retention.SpanOf(720 * time.Hour),
				Recovery:   retention.SpanOf(48 * time.Hour),
			},
			"sales-copilot": {
				Prompt:     retention.SpanOf(720 * time.Hour),
				Attachment: retention.SpanOf(336 * time.Hour),
				Summary:    retention.SpanOf(1440 * time.Hour),
				Recovery:   retention.SpanOf(168 * time.Hour),
			},
			"doc-insight": {
				Attachment: retention.SpanOf(24 * time.Hour),
				Summary:    retention.SpanOf(168 * time.Hour),
			},
			"compliance-review": {
				Prompt:     retention.SpanOf(2160 * time.Hour),
				Attachment: retention.SpanOf(720 * time.Hour),
				Summary:    retention.SpanOf(4320 * time.Hour),
				Recovery:   retention.SpanOf(168 * time.Hour),
			},
		},
		Tenants: map[string]retention.Rules{
			"acme": {
				Prompt:     retention.SpanOf(336 * time.Hour),
				Attachment: retention.SpanOf(336 * time.Hour),
				Summary:    retention.SpanOf(720 * time.Hour),
				Recovery:   retention.SpanOf(72 * time.Hour),
			},
			"globex": {
				Summary:  retention.SpanOf(168 * time.Hour),
				Recovery: retention.SpanOf(24 * time.Hour),
			},
			"initech": {
				Prompt:     retention.SpanOf(96 * time.Hour),
				Attachment: retention.SpanOf(48 * time.Hour),
				Recovery:   retention.SpanOf(12 * time.Hour),
			},
		},
		Users: map[string]retention.Rules{
			"u-1002": {
				Prompt:   retention.SpanOf(48 * time.Hour),
				Recovery: retention.SpanOf(24 * time.Hour),
			},
			"u-2001": {
				Summary:  retention.SpanOf(48 * time.Hour),
				Recovery: retention.SpanOf(6 * time.Hour),
			},
			"u-3002": {
				Attachment: retention.SpanOf(24 * time.Hour),
				Recovery:   retention.SpanOf(12 * time.Hour),
			},
		},
	}
}
