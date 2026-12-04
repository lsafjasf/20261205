// Package status 把租户停用状态渲染为终端状态页（纯文本输出）。
// 状态页是 CLI 的呈现层：不启动 Web 服务，所有信息来自 JSON 状态文件。
package status

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"tenantdeactivate/internal/state"
)

// Bundle 是状态页的全部输入。
type Bundle struct {
	Tenant     *state.TenantRecord  `json:"tenant"`
	ExportJob  *state.SegmentJob    `json:"export_job,omitempty"`
	DeleteJob  *state.SegmentJob    `json:"delete_job,omitempty"`
	Purge      *state.PurgeSchedule `json:"purge,omitempty"`
	AuditCount int                  `json:"audit_count"`
	Artifacts  []string             `json:"artifacts,omitempty"`
}

var stageLabels = map[string]string{
	"freeze":                   "冻结租户",
	"revoke_model_permissions": "撤销模型权限",
	"disable_api_keys":         "停用 API Key",
	"stop_task_queues":         "停止任务队列",
	"export_data":              "分段导出数据",
	"delete_data":              "分段删除数据",
	"schedule_data_purge":      "安排数据清除",
}

var stageOrder = []string{
	"freeze", "revoke_model_permissions", "disable_api_keys",
	"stop_task_queues", "export_data", "delete_data", "schedule_data_purge",
}

// Render 生成纯文本状态页。
func Render(b Bundle) string {
	var sb strings.Builder
	rule := strings.Repeat("=", 72)
	thin := strings.Repeat("-", 72)
	sb.WriteString(rule + "\n")
	sb.WriteString("  租户停用状态页 · Tenant Deactivation Status\n")
	if b.Tenant != nil {
		sb.WriteString(fmt.Sprintf("  租户: %s  名称: %s\n", b.Tenant.TenantID, b.Tenant.Name))
	}
	sb.WriteString(rule + "\n")

	if b.Tenant == nil {
		sb.WriteString("（尚未找到租户状态记录，请先执行 init 或 demo）\n")
		return sb.String()
	}

	sb.WriteString("  总体状态: " + overallStatus(b.Tenant) + "\n")
	sb.WriteString("  冻结策略: 停用未完成前租户保持 frozen，任何失败均阻止标记完成\n")
	sb.WriteString("  更新时间: " + formatTime(b.Tenant.UpdatedAt) + "\n")
	if b.Tenant.FrozenAt != nil {
		sb.WriteString("  冻结时间: " + formatTime(*b.Tenant.FrozenAt) + "\n")
	}
	if b.Tenant.Deactivation != nil {
		if b.Tenant.Deactivation.CompletedAt != nil {
			sb.WriteString("  完成时间: " + formatTime(*b.Tenant.Deactivation.CompletedAt) + "\n")
		}
		if b.Tenant.Deactivation.MockBaseURL != "" {
			sb.WriteString("  本地 Mock: " + b.Tenant.Deactivation.MockBaseURL + "\n")
		}
	}

	sb.WriteString("\n  阶段明细 Stages\n")
	sb.WriteString("  " + thin + "\n")
	sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", pad("状态", 8), pad("阶段", 26), "说明"))
	for _, name := range stageOrder {
		st := b.Tenant.Deactivation.Stages[name]
		icon, statusText := stageIcon(st)
		label := stageLabels[name]
		detail := "待执行"
		if st != nil {
			switch st.Status {
			case state.StageDone:
				detail = st.Summary
				if detail == "" {
					detail = "完成"
				}
			case state.StageFailed:
				detail = "失败: " + st.Error
			case state.StageRunning:
				detail = fmt.Sprintf("执行中（第 %d 次尝试）", st.Attempts)
			default:
				detail = "待执行"
			}
		}
		sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", pad(icon, 8), pad(label+" "+statusText, 26), detail))
	}

	if b.ExportJob != nil || b.DeleteJob != nil {
		sb.WriteString("\n  分段任务 Segment Jobs（检查点 JSON 可跨进程恢复）\n")
		sb.WriteString("  " + thin + "\n")
		sb.WriteString(fmt.Sprintf("  %s %s %s %s %s %s\n",
			pad("任务", 8), pad("段", 5), pad("状态", 9), pad("记录", 5), pad("尝试", 4), "校验 / 产物 / 错误"))
		writeJobRows(&sb, "export", b.ExportJob)
		writeJobRows(&sb, "delete", b.DeleteJob)
	}

	if b.Tenant.Deactivation != nil && len(b.Tenant.Deactivation.Failures) > 0 {
		sb.WriteString("\n  失败原因 Failures（已写入租户 JSON，恢复后仍保留历史）\n")
		sb.WriteString("  " + thin + "\n")
		for _, f := range b.Tenant.Deactivation.Failures {
			scope := f.Stage
			if f.Segment > 0 {
				scope = fmt.Sprintf("%s#%d", f.Stage, f.Segment)
			}
			sb.WriteString(fmt.Sprintf("  - [%s] %s%s\n", scope, formatTime(f.At), attemptSuffix(f.Attempt)))
			sb.WriteString(fmt.Sprintf("    %s\n", f.Error))
		}
	}

	if b.Purge != nil {
		sb.WriteString("\n  数据清除计划 Purge Schedule\n")
		sb.WriteString("  " + thin + "\n")
		sb.WriteString("  计划编号: " + b.Purge.PurgeID + "\n")
		sb.WriteString("  计划状态: " + b.Purge.Status + "\n")
		sb.WriteString("  计划执行: " + formatTime(b.Purge.ScheduledAt) + scheduleDueHint(b.Purge) + "\n")
		sb.WriteString(fmt.Sprintf("  导出包: %d 个\n", b.Purge.ExportSegments))
		for _, bundle := range b.Purge.ExportBundles {
			sb.WriteString("    - " + bundle + "\n")
		}
		if b.Purge.CompletedAt != nil {
			sb.WriteString("  清除完成: " + formatTime(*b.Purge.CompletedAt) + "\n")
		}
	}

	sb.WriteString("\n  状态文件 Artifacts（JSON）\n")
	sb.WriteString("  " + thin + "\n")
	for _, p := range b.Artifacts {
		sb.WriteString("  - " + p + "\n")
	}
	sb.WriteString(fmt.Sprintf("  审计条目: %d 条（仅含时间 / 租户 / 动作 / 结果 / 摘要，不含密钥与业务数据）\n", b.AuditCount))
	sb.WriteString(rule + "\n")
	return sb.String()
}

// RenderJSON 输出状态包 JSON（供脚本 / 评测读取）。
func RenderJSON(b Bundle) (string, error) {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}

func writeJobRows(sb *strings.Builder, kind string, job *state.SegmentJob) {
	if job == nil {
		return
	}
	for _, seg := range job.Segments {
		extra := seg.Artifact
		if seg.Checksum != "" {
			extra = "sha256:" + short(seg.Checksum, 12) + "  " + seg.Artifact
		}
		if seg.Status == state.StageFailed && seg.Error != "" {
			extra = "错误: " + seg.Error
		}
		sb.WriteString(fmt.Sprintf("  %s %s %s %s %s %s\n",
			pad(kind, 8),
			pad(fmt.Sprintf("#%d", seg.Index), 5),
			pad(seg.Status, 9),
			pad(fmt.Sprintf("%d", seg.Records), 5),
			pad(fmt.Sprintf("%d", seg.Attempts), 4),
			extra))
	}
}

func overallStatus(rec *state.TenantRecord) string {
	switch rec.Status {
	case state.TenantDeactivated:
		return "已停用 deactivated（全部阶段成功，租户完成停用）"
	case state.TenantFrozen:
		if rec.Deactivation != nil && rec.Deactivation.LastError != nil {
			return "冻结 frozen（停用未完成，存在失败，等待恢复）"
		}
		return "冻结 frozen（停用流程进行中）"
	case state.TenantActive:
		return "活跃 active（尚未开始停用）"
	default:
		return rec.Status
	}
}

func stageIcon(st *state.StageState) (string, string) {
	if st == nil {
		return "[--]", "pending"
	}
	switch st.Status {
	case state.StageDone:
		return "[OK]", "done"
	case state.StageFailed:
		return "[FAIL]", "failed"
	case state.StageRunning:
		return "[..]", "running"
	default:
		return "[--]", "pending"
	}
}

func scheduleDueHint(p *state.PurgeSchedule) string {
	if p.Status == state.PurgeCompleted {
		return "（已执行清除）"
	}
	if time.Now().After(p.ScheduledAt) {
		return "（已到期，可运行 purge 执行）"
	}
	return "（未到期）"
}

func attemptSuffix(attempt int) string {
	if attempt > 0 {
		return fmt.Sprintf(" · 第 %d 次尝试", attempt)
	}
	return ""
}

func formatTime(t time.Time) string {
	return t.Local().Format("2006-01-02 15:04:05 MST")
}

// displayWidth 按终端习惯计算字符串显示宽度（中日韩全角字符计 2）。
func displayWidth(s string) int {
	width := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hangul, r) ||
			unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) ||
			(r >= 0xFF00 && r <= 0xFF60) || (r >= 0xFFE0 && r <= 0xFFE6) {
			width += 2
		} else {
			width++
		}
	}
	return width
}

// pad 按显示宽度右侧补空格，保证中英文混排对齐。
func pad(s string, width int) string {
	if w := displayWidth(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

func short(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
