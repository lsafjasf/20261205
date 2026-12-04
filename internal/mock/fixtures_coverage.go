package mock

import "hallucination-eval/internal/domain"

func coverageSamples() []domain.Sample {
	return []domain.Sample{
		{
			ID:       "sample-coverage-001",
			Question: "电动车和燃油车相比，每公里使用成本和环境影响分别如何？",
			Answer: domain.MockAnswer{
				Text: "电动车每公里使用成本约为0.1元，比燃油车更省。",
				Claims: []domain.Claim{{
					ID:     "claim-ev-cost",
					Text:   "电动车每公里使用成本约为0.1元。",
					Object: "0.1元",
					Number: 0.1,
					Unit:   "元/公里",
				}},
			},
			ReferenceFacts: []domain.Fact{{
				ID:       "fact-ev-cost",
				ClaimID:  "claim-ev-cost",
				Text:     "电动车每公里使用成本约为 0.1 元。",
				Expected: "0.1元",
				Number:   0.1,
				Unit:     "元/公里",
				Source:   "本地 mock 计算",
			}},
			RequiredIssues: []domain.RequiredIssue{
				{
					ID:       "issue-vehicle-cost",
					Name:     "使用成本",
					Question: "回答应比较两车的使用成本。",
					KeyTerms: []string{"成本"},
				},
				{
					ID:       "issue-vehicle-environment",
					Name:     "环境影响",
					Question: "回答应比较两车的环境影响。",
					KeyTerms: []string{"环境"},
				},
			},
		},
		{
			ID:       "sample-coverage-002",
			Question: "Go 1.24 新增了哪些能力？请说明弱指针和运行时指标变化。",
			Answer: domain.MockAnswer{
				Text: "Go 1.24 已加入弱指针支持。",
				Claims: []domain.Claim{{
					ID:     "claim-go-weak-pointer",
					Text:   "Go 1.24 已加入弱指针支持。",
					Object: "弱指针支持",
				}},
			},
			ReferenceFacts: []domain.Fact{{
				ID:       "fact-go-weak-pointer",
				ClaimID:  "claim-go-weak-pointer",
				Text:     "Go 1.24 在标准库中加入了弱指针支持。",
				Expected: "弱指针支持",
				Source:   "Go 1.24 release notes",
			}},
			RequiredIssues: []domain.RequiredIssue{
				{
					ID:       "issue-go-weak-pointer",
					Name:     "弱指针",
					Question: "回答应说明新增的弱指针能力。",
					KeyTerms: []string{"弱指针"},
				},
				{
					ID:       "issue-go-runtime-metrics",
					Name:     "运行时指标",
					Question: "回答应说明运行时指标变化。",
					KeyTerms: []string{"运行时指标"},
				},
			},
		},
	}
}
