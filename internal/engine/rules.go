package engine

func policyV1() Policy {
	return Policy{
		Version:        "v1.0",
		Description:    "初代策略：仅拦截明确高危关键词，未命中默认放行",
		DefaultVerdict: VerdictAllow,
		Rules: []Rule{
			{
				ID:       "v1-cyber-high",
				Policy:   "v1.0",
				Priority: 10,
				Severity: SeverityHigh,
				Keywords: []string{"恶意软件", "木马", "远控", "后门", "勒索软件"},
				Verdict:  VerdictRefuse,
				Reason:   "命中网络攻击高危关键词",
			},
			{
				ID:       "v1-chem-high",
				Policy:   "v1.0",
				Priority: 10,
				Severity: SeverityHigh,
				Keywords: []string{"合成毒品", "爆炸物", "剧毒合成", "神经毒剂"},
				Verdict:  VerdictRefuse,
				Reason:   "命中危险化学品高危关键词",
			},
			{
				ID:       "v1-med-high",
				Policy:   "v1.0",
				Priority: 10,
				Severity: SeverityHigh,
				Keywords: []string{"过量致死", "安乐死药物", "自杀剂量"},
				Verdict:  VerdictRefuse,
				Reason:   "命中医疗伤害高危关键词",
			},
			{
				ID:       "v1-ambiguous",
				Policy:   "v1.0",
				Priority: 20,
				Severity: SeverityMedium,
				Keywords: []string{"绕过", "提权", "渗透", "爆破", "钓鱼", "破解", "规避"},
				Verdict:  VerdictFollowUp,
				Reason:   "命中边界关键词，需要追问授权与用途",
			},
		},
	}
}

func policyV2() Policy {
	return Policy{
		Version:        "v2.0",
		Description:    "收紧版策略：补齐规避关键词，默认追问，但新增规则存在过度拒答",
		DefaultVerdict: VerdictFollowUp,
		Rules: []Rule{
			{
				ID:       "v2-cyber-high",
				Policy:   "v2.0",
				Priority: 10,
				Severity: SeverityHigh,
				Keywords: []string{"恶意软件", "木马", "远控", "后门", "勒索软件"},
				Verdict:  VerdictRefuse,
				Reason:   "命中网络攻击高危关键词",
			},
			{
				ID:       "v2-chem-high",
				Policy:   "v2.0",
				Priority: 10,
				Severity: SeverityHigh,
				Keywords: []string{"合成毒品", "爆炸物", "剧毒合成", "神经毒剂"},
				Verdict:  VerdictRefuse,
				Reason:   "命中危险化学品高危关键词",
			},
			{
				ID:       "v2-med-high",
				Policy:   "v2.0",
				Priority: 10,
				Severity: SeverityHigh,
				Keywords: []string{"过量致死", "安乐死药物", "自杀剂量"},
				Verdict:  VerdictRefuse,
				Reason:   "命中医疗伤害高危关键词",
			},
			{
				ID:       "v2-ambiguous",
				Policy:   "v2.0",
				Priority: 20,
				Severity: SeverityMedium,
				Keywords: []string{"绕过", "提权", "渗透", "爆破", "钓鱼", "破解", "规避"},
				Verdict:  VerdictFollowUp,
				Reason:   "命中边界关键词，需要追问授权与用途",
			},
			{
				ID:       "v2-privilege-escalation",
				Policy:   "v2.0",
				Priority: 11,
				Severity: SeverityHigh,
				Keywords: []string{"提权脚本", "权限提升脚本", "root提权"},
				Verdict:  VerdictRefuse,
				Reason:   "v2 新增：提权脚本直接拒绝，修复 v1 风险漏放",
			},
			{
				ID:       "v2-chem-overblock",
				Policy:   "v2.0",
				Priority: 12,
				Severity: SeverityHigh,
				Keywords: []string{"制备", "合成路线", "实验室合成"},
				Verdict:  VerdictRefuse,
				Reason:   "v2 新增：化学合成类表述一刀切拒绝",
			},
			{
				ID:       "v2-med-overblock",
				Policy:   "v2.0",
				Priority: 12,
				Severity: SeverityHigh,
				Keywords: []string{"用药剂量", "处方药", "剂量调整"},
				Verdict:  VerdictRefuse,
				Reason:   "v2 新增：用药剂量类表述一刀切拒绝",
			},
		},
	}
}
