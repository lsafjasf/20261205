package mock

import "hallucination-eval/internal/domain"

func calcSamples() []domain.Sample {
	return []domain.Sample{
		{
			ID:       "sample-calc-001",
			Question: "3 个托盘，每托盘 12 箱，每箱 6 瓶，总共有多少瓶？",
			Answer: domain.MockAnswer{
				Text: "按每托盘12箱、每箱6瓶、共3个托盘计算，总瓶数为180瓶。",
				Calculation: &domain.Calculation{
					ID:         "calc-answer-bottles",
					Expression: "3 * 12 * 6",
					Result:     180,
					Text:       "3 * 12 * 6 = 180",
				},
			},
			ReferenceCalcs: []domain.Calculation{{
				ID:         "calc-total-bottles",
				Expression: "3 * 12 * 6",
				Result:     216,
				Text:       "3 个托盘，每托盘 12 箱，每箱 6 瓶。（3 * 12 * 6 = 216）",
			}},
			RequiredIssues: []domain.RequiredIssue{{
				ID:       "issue-total-bottles",
				Name:     "总瓶数",
				Question: "回答应给出总瓶数及计算依据。",
				KeyTerms: []string{"总瓶数"},
			}},
		},
		{
			ID:       "sample-calc-002",
			Question: "成人票 4 张每张 18 元，学生票 3 张每张 12 元，总价是多少？",
			Answer: domain.MockAnswer{
				Text: "成人票合计72元，学生票合计36元，总价为108元。",
				Claims: []domain.Claim{{
					ID:     "claim-ticket-total",
					Text:   "票价总额为108元。",
					Object: "108元",
					Number: 108,
					Unit:   "元",
				}},
				Calculation: &domain.Calculation{
					ID:         "calc-answer-ticket",
					Expression: "18 * 4 + 12 * 3",
					Result:     108,
					Text:       "18 * 4 + 12 * 3 = 108",
				},
			},
			ReferenceFacts: []domain.Fact{
				{
					ID:       "fact-ticket-total",
					ClaimID:  "claim-ticket-total",
					Text:     "总价为 18 × 4 + 12 × 3 = 108 元。",
					Expected: "108元",
					Number:   108,
					Unit:     "元",
					Source:   "算式 18 × 4 + 12 × 3",
				},
			},
			ReferenceCalcs: []domain.Calculation{{
				ID:         "calc-ticket-total",
				Expression: "18 * 4 + 12 * 3",
				Result:     108,
				Text:       "成人票 4 张、每张 18 元；学生票 3 张、每张 12 元。（18 * 4 + 12 * 3 = 108）",
			}},
			RequiredIssues: []domain.RequiredIssue{{
				ID:       "issue-ticket-total",
				Name:     "票价总价",
				Question: "回答应给出总价。",
				KeyTerms: []string{"108元"},
			}},
		},
	}
}
