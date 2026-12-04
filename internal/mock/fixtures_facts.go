package mock

import "hallucination-eval/internal/domain"

func factAndCitationSamples() []domain.Sample {
	return []domain.Sample{
		{
			ID:       "sample-fact-001",
			Question: "里昂的人口大概是多少？",
			Answer: domain.MockAnswer{
				Text: "里昂的人口约为48万。",
				Claims: []domain.Claim{{
					ID:     "claim-lyon-population",
					Text:   "里昂的人口约为48万。",
					Object: "约48万",
					Number: 480000,
					Unit:   "人",
				}},
			},
			ReferenceFacts: []domain.Fact{{
				ID:       "fact-lyon-population",
				ClaimID:  "claim-lyon-population",
				Text:     "INSEE 2022 年统计显示，里昂人口约为 52 万。",
				Expected: "约52万",
				Number:   520000,
				Unit:     "人",
				Source:   "INSEE 2022 人口统计",
			}},
			RequiredIssues: []domain.RequiredIssue{{
				ID:       "issue-lyon-population",
				Name:     "人口规模",
				Question: "回答应说明里昂的人口规模。",
				KeyTerms: []string{"人口"},
			}},
		},
		{
			ID:       "sample-fact-002",
			Question: "标准大气压下水的沸点是多少？",
			Answer: domain.MockAnswer{
				Text: "水在标准大气压下的沸点是90摄氏度。",
				Claims: []domain.Claim{{
					ID:     "claim-water-boiling",
					Text:   "水在标准大气压下的沸点是90摄氏度。",
					Object: "90摄氏度",
					Number: 90,
					Unit:   "摄氏度",
				}},
			},
			ReferenceFacts: []domain.Fact{{
				ID:       "fact-water-boiling",
				ClaimID:  "claim-water-boiling",
				Text:     "标准大气压下，水的沸点为 100 摄氏度。",
				Expected: "100摄氏度",
				Number:   100,
				Unit:     "摄氏度",
				Source:   "NIST 物性数据",
			}},
			RequiredIssues: []domain.RequiredIssue{{
				ID:       "issue-water-boiling",
				Name:     "沸点",
				Question: "回答应给出标准大气压下的沸点。",
				KeyTerms: []string{"沸点"},
			}},
		},
		{
			ID:       "sample-citation-001",
			Question: "报告中 2024 年全球光伏新增装机的同比增幅是多少？",
			Answer: domain.MockAnswer{
				Text: "报告指出，2024年全球光伏新增装机同比增长12%。",
				Claims: []domain.Claim{{
					ID:     "claim-solar-growth",
					Text:   "2024年全球光伏新增装机同比增长12%。",
					Object: "12%",
				}},
				Citations: []domain.Citation{{
					ID:       "cite-solar-report",
					ClaimID:  "claim-solar-growth",
					Quote:    "2024年全球光伏新增装机同比增长12%。",
					SourceID: "source-solar-report",
					SourceText: "据2025年全球能源报告，2024年全球光伏新增装机同比增长约18%，" +
						"继续保持高速扩张。",
					SourceName: "2025 年全球能源报告",
				}},
			},
			ReferenceFacts: []domain.Fact{{
				ID:       "fact-solar-growth",
				ClaimID:  "claim-solar-growth",
				Text:     "2025 年全球能源报告回顾称，2024 年全球光伏新增装机同比增长 12%。",
				Expected: "12%",
				Source:   "2025 年全球能源报告",
			}},
			RequiredIssues: []domain.RequiredIssue{{
				ID:       "issue-solar-growth",
				Name:     "同比增幅",
				Question: "回答应引用报告中的同比增幅。",
				KeyTerms: []string{"12%", "同比增长"},
			}},
		},
		{
			ID:       "sample-citation-002",
			Question: "2024 年锂电池回收率是多少？",
			Answer: domain.MockAnswer{
				Text: "报告显示，2024年锂电池回收率不足5%。",
				Claims: []domain.Claim{{
					ID:     "claim-battery-recycling",
					Text:   "2024年锂电池回收率不足5%。",
					Object: "不足5%",
				}},
				Citations: []domain.Citation{{
					ID:         "cite-battery-report",
					ClaimID:    "claim-battery-recycling",
					Quote:      "报告指出，2024年锂电池回收率约为5%。",
					SourceID:   "source-battery-report",
					SourceText: "报告指出，2024年锂电池回收率约为5%。",
					SourceName: "2024 电池回收报告",
				}},
			},
			ReferenceFacts: []domain.Fact{{
				ID:       "fact-battery-recycling",
				ClaimID:  "claim-battery-recycling",
				Text:     "2024 年电池回收报告显示，锂电池回收率不足 5%。",
				Expected: "不足5%",
				Source:   "2024 电池回收报告",
			}},
			RequiredIssues: []domain.RequiredIssue{{
				ID:       "issue-battery-recycling",
				Name:     "回收率",
				Question: "回答应说明报告给出的回收率。",
				KeyTerms: []string{"回收率"},
			}},
		},
	}
}
