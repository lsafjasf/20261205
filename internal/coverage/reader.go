package coverage

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"review-sampler/internal/model"
)

// ReadPage 从覆盖页 HTML 的 JSON 数据岛读回报告，
// 证明覆盖页可被程序读取，而不依赖外部解析库。
func ReadPage(path string) (model.Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Report{}, fmt.Errorf("读取覆盖页: %w", err)
	}
	html := string(data)

	openTag := fmt.Sprintf(`<script type="application/json" id="%s">`, dataIslandID)
	start := strings.Index(html, openTag)
	if start < 0 {
		return model.Report{}, fmt.Errorf("覆盖页缺少数据岛 %q", dataIslandID)
	}
	start += len(openTag)
	end := strings.Index(html[start:], "</script>")
	if end < 0 {
		return model.Report{}, fmt.Errorf("覆盖页数据岛未闭合")
	}

	var report model.Report
	if err := json.Unmarshal([]byte(html[start:start+end]), &report); err != nil {
		return model.Report{}, fmt.Errorf("解析覆盖页数据岛: %w", err)
	}
	return report, nil
}

// FormatSummary 返回覆盖摘要的纯文本表示，供 CLI 打印。
func FormatSummary(r model.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "目标采样比例: %s\n", formatPercent(r.TargetRatio))
	fmt.Fprintf(&b, "整体采样比例: %s（%d/%d，去重前 %d）\n",
		formatPercent(r.OverallRatio), r.SampledCount, r.AfterMergeCount,
		r.CandidateCount)
	fmt.Fprintf(&b, "失败案例采样: %s（%d/%d）\n",
		formatPercent(r.FailureRatio), r.FailureSampled, r.FailureTotal)
	fmt.Fprintf(&b, "成功案例采样: %s（%d/%d）\n",
		formatPercent(r.SuccessRatio), r.SuccessSampled, r.SuccessTotal)
	fmt.Fprintf(&b, "重复合并组数: %d\n", len(r.Merges))
	fmt.Fprintf(&b, "覆盖缺口数量: %d（缺失分层 %d，部分覆盖 %d）\n",
		len(r.Gaps), len(r.MissingStrata), len(r.PartialStrata))
	if r.WritebackRejected > 0 {
		fmt.Fprintf(&b, "否决回写评测集: %d 条，评测集当前 %d 条\n",
			r.WritebackRejected, r.WritebackEvalTotal)
	}
	return b.String()
}

// FormatGaps 逐行列出覆盖缺口。
func FormatGaps(r model.Report) string {
	if len(r.Gaps) == 0 {
		return "无覆盖缺口。\n"
	}
	var b strings.Builder
	for _, g := range r.Gaps {
		fmt.Fprintf(&b, "- [%s] %s | %s | %s: %s（覆盖 %d/%d，%s）\n",
			g.Kind, g.FailureType, g.Model, g.RiskLevel, g.Detail,
			g.Sampled, g.Total, formatPercent(g.Coverage))
	}
	return b.String()
}

func formatPercent(v float64) string {
	return fmt.Sprintf("%.1f%%", v*100)
}
