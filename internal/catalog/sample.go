package catalog

// SampleTargets is the local, mock-backed permission registry used by
// the demo. No real account data or external models are involved.
func SampleTargets() []Target {
	return []Target{
		{
			ID:          "data.contacts",
			Kind:        KindData,
			Name:        "本地通讯录样例",
			Description: "读取内置 mock 通讯录，仅含虚构联系人，不访问真实通讯录。",
		},
		{
			ID:          "data.notes",
			Kind:        KindData,
			Name:        "本地笔记样例",
			Description: "读取内置 mock 笔记片段，全部数据随程序内置，不读取磁盘个人文件。",
		},
		{
			ID:          "model.summary",
			Kind:        KindModel,
			Name:        "文本摘要（mock 模型）",
			Description: "由本地确定性 mock 生成摘要，不发起任何网络请求，也不调用真实模型。",
		},
		{
			ID:          "model.sentiment",
			Kind:        KindModel,
			Name:        "情感分析（mock 模型）",
			Description: "由本地规则 mock 输出情感标签，结果可复现，无需上传任何数据。",
		},
		{
			ID:           "action.export",
			Kind:         KindAction,
			Name:         "导出报告文件",
			Description:  "在数据目录写入一份报告文件；写入后不会被自动回收或删除。",
			Irreversible: true,
		},
		{
			ID:           "action.purge",
			Kind:         KindAction,
			Name:         "清空 mock 工作区",
			Description:  "删除 mock 工作区中的临时产物；删除后无法通过本程序恢复。",
			Irreversible: true,
		},
		{
			ID:          "data.weather",
			Kind:        KindData,
			Name:        "天气样例数据",
			Description: "读取内置虚构天气记录，用于轻量功能演示。",
		},
		{
			ID:          "model.forecast",
			Kind:        KindModel,
			Name:        "趋势预测（mock 模型）",
			Description: "基于内置样例序列做本地算术预测，纯本地计算。",
		},
	}
}

// SampleFeatures wires the mock targets into two demo features.
func SampleFeatures() []Feature {
	return []Feature{
		{
			ID:      "insight-briefing",
			Name:    "洞察简报",
			Summary: "汇总通讯录与笔记样例，演示 mock 摘要与情感分析，并可导出报告。",
			TargetIDs: []string{
				"data.contacts",
				"data.notes",
				"model.summary",
				"model.sentiment",
				"action.export",
				"action.purge",
			},
		},
		{
			ID:      "weather-lens",
			Name:    "天气速览",
			Summary: "读取虚构天气记录，用本地 mock 预测趋势，轻量展示授权流程。",
			TargetIDs: []string{
				"data.weather",
				"model.forecast",
			},
		},
	}
}

// Sample builds the validated catalog used by the shipped binary.
func Sample() (*Catalog, error) {
	return New(SampleFeatures(), SampleTargets())
}
