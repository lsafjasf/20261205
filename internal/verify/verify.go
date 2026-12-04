// Package verify 从落盘 JSON 复算并校验透明面板产物：
// 记录与配置版本的绑定、成本恒等式、边界/降级证据链、预算台账汇总。
// 供 `modelpanel verify` 命令与 CI/评审直接调用。
package verify

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"modelpanel/internal/configstore"
	"modelpanel/internal/domain"
)

// Report 是校验结果。
type Report struct {
	Records     int
	Routed      int
	Denied      int
	NoCandidate int
	Versions    int
	CostChecks  int
	Warnings    []string
	Errors      []string
}

// Run 执行校验并把人类可读报告写到 out；存在硬错误时返回错误。
func Run(configPath, dataDir string, out io.Writer) error {
	rep, err := Check(configPath, dataDir)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "校验路由产物：%s\n", dataDir)
	fmt.Fprintf(out, "  路由记录 %d 条（成功 %d / 边界拒绝 %d / 无候选 %d）\n", rep.Records, rep.Routed, rep.Denied, rep.NoCandidate)
	fmt.Fprintf(out, "  配置版本 %d 个；成本恒等式复算通过 %d 条\n", rep.Versions, rep.CostChecks)
	for _, w := range rep.Warnings {
		fmt.Fprintf(out, "  警告: %s\n", w)
	}
	if len(rep.Errors) > 0 {
		fmt.Fprintln(out, "VERIFY FAILED:")
		for _, e := range rep.Errors {
			fmt.Fprintf(out, "  - %s\n", e)
		}
		return fmt.Errorf("verify 发现 %d 个问题", len(rep.Errors))
	}
	fmt.Fprintln(out, "VERIFY OK：路由理由、实际降级原因、配置版本与预算台账一致。")
	return nil
}

// Check 执行全部不变量检查。
func Check(configPath, dataDir string) (Report, error) {
	var rep Report

	if _, err := configstore.LoadFile(configPath); err != nil {
		rep.Errors = append(rep.Errors, "当前配置文件无法加载: "+err.Error())
	}

	recordsRaw, err := os.ReadFile(filepath.Join(dataDir, storeRecordsFile))
	if err != nil {
		return rep, fmt.Errorf("读取 %s 失败: %w（先运行 modelpanel demo 或 serve 产生记录）", storeRecordsFile, err)
	}
	var recordsFile domain.RecordsFile
	if err := json.Unmarshal(recordsRaw, &recordsFile); err != nil {
		return rep, fmt.Errorf("解析 %s 失败: %w", storeRecordsFile, err)
	}
	rep.Records = len(recordsFile.Records)
	if rep.Records == 0 {
		rep.Errors = append(rep.Errors, "routing_records.json 中没有记录")
	}

	versionsRaw, err := os.ReadFile(filepath.Join(dataDir, storeVersionsFile))
	if err != nil {
		return rep, fmt.Errorf("读取 %s 失败: %w", storeVersionsFile, err)
	}
	var versionsFile domain.VersionsFile
	if err := json.Unmarshal(versionsRaw, &versionsFile); err != nil {
		return rep, fmt.Errorf("解析 %s 失败: %w", storeVersionsFile, err)
	}
	rep.Versions = len(versionsFile.Versions)
	if rep.Versions == 0 {
		rep.Errors = append(rep.Errors, "config_versions.json 中没有配置版本")
	}
	versionByChecksum := map[string]domain.ConfigVersionRecord{}
	for _, v := range versionsFile.Versions {
		versionByChecksum[v.Checksum] = v
	}

	budgetByTenant := map[string]float64{}
	if budgetRaw, err := os.ReadFile(filepath.Join(dataDir, storeBudgetFile)); err == nil {
		var budget domain.BudgetState
		if err := json.Unmarshal(budgetRaw, &budget); err != nil {
			rep.Errors = append(rep.Errors, "budget_state.json 解析失败: "+err.Error())
		} else {
			for tenant, t := range budget.Tenants {
				budgetByTenant[tenant] = t.SpentUSD
			}
		}
	} else {
		rep.Warnings = append(rep.Warnings, "缺少 budget_state.json，跳过预算台账汇总核对")
	}

	spendByTenant := map[string]float64{}
	for i := range recordsFile.Records {
		rec := recordsFile.Records[i]
		checkRecord(&rep, rec, versionByChecksum, spendByTenant)
	}

	for tenant, spent := range spendByTenant {
		ledger, ok := budgetByTenant[tenant]
		if !ok {
			rep.Errors = append(rep.Errors, fmt.Sprintf("租户 %s 有成功计费记录 $%.6f，但预算台账中不存在", tenant, spent))
			continue
		}
		if diff := spent - ledger; diff > 1e-4 || diff < -1e-4 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("租户 %s 记录汇总费用 $%.6f 与预算台账 $%.6f 不一致（差 %.6f）", tenant, spent, ledger, diff))
		}
	}
	return rep, nil
}

const (
	storeRecordsFile  = "routing_records.json"
	storeVersionsFile = "config_versions.json"
	storeBudgetFile   = "budget_state.json"
)

func checkRecord(rep *Report, rec domain.RouteRecord, versions map[string]domain.ConfigVersionRecord, spendByTenant map[string]float64) {
	if rec.ID == "" {
		rep.Errors = append(rep.Errors, "存在缺少 ID 的路由记录")
	}
	if rec.CreatedAt == "" {
		rep.Errors = append(rep.Errors, "记录 "+rec.ID+" 缺少 created_at")
	}
	vr, ok := versions[rec.ConfigChecksum]
	if !ok {
		rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 绑定的配置指纹 %s 不在 config_versions.json 中", rec.ID, rec.ConfigChecksum))
		return
	}
	cfg := vr.Config

	for _, rule := range rec.TriggeredRules {
		if _, ok := domain.FindRule(cfg, rule.RuleID); !ok {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 触发了配置快照中不存在的规则 %s", rec.ID, rule.RuleID))
		}
		if rule.Kind == domain.RuleKindDegradation && strings.Contains(rule.RuleID, "FAULT") && strings.TrimSpace(rule.ActualReason) == "" {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 的故障降级规则 %s 缺少实际原因", rec.ID, rule.RuleID))
		}
	}

	switch rec.Status {
	case domain.StatusRouted:
		rep.Routed++
		if rec.HTTPStatus != 200 || rec.Response == nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 状态 routed 但 HTTP=%d 或缺少 mock 响应", rec.ID, rec.HTTPStatus))
		}
		winner, ok := domain.FindModel(cfg, rec.SelectedModelID)
		if !ok {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 选中模型 %s 不在其配置快照中", rec.ID, rec.SelectedModelID))
			return
		}
		selectedTraces := 0
		var selectedTrace *domain.CandidateTrace
		for i := range rec.Candidates {
			c := rec.Candidates[i]
			if c.Selected {
				selectedTraces++
				selectedTrace = &rec.Candidates[i]
			}
			if c.ModelID == rec.SelectedModelID && c.Outcome != domain.CandSelected {
				rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 选中模型轨迹 outcome=%s 而非 selected", rec.ID, c.Outcome))
			}
		}
		if selectedTraces != 1 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 应有且仅有一个 selected 候选，实际 %d", rec.ID, selectedTraces))
		}
		usage := domain.TokenEstimate{}
		if rec.Response != nil {
			usage = domain.TokenEstimate{InputTokens: rec.Response.Usage.InputTokens, OutputTokens: rec.Response.Usage.OutputTokens}
			if rec.Response.ModelID != rec.SelectedModelID {
				rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s mock 响应模型 %s 与选中 %s 不一致", rec.ID, rec.Response.ModelID, rec.SelectedModelID))
			}
		} else if selectedTrace != nil && selectedTrace.ActualUsage != nil {
			usage = domain.TokenEstimate{InputTokens: selectedTrace.ActualUsage.InputTokens, OutputTokens: selectedTrace.ActualUsage.OutputTokens}
		}
		expected := domain.CostOf(winner.Price, usage)
		if diff := expected - rec.Budget.ActualCostUSD; diff > 1e-6 || diff < -1e-6 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 成本恒等式不成立：按单价复算 $%.6f，记录 $%.6f", rec.ID, expected, rec.Budget.ActualCostUSD))
		}
		if rec.Response != nil {
			if diff := expected - rec.Response.CostUSD; diff > 1e-6 || diff < -1e-6 {
				rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s mock 响应费用 $%.6f 与复算 $%.6f 不一致", rec.ID, rec.Response.CostUSD, expected))
			}
		}
		rep.CostChecks++
		if rec.Budget.ActualCostUSD > rec.Budget.RequestMaxUSD+1e-6 || !rec.Budget.WithinRequestBudget {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 实际费用 $%.6f 超出请求预算 $%.6f", rec.ID, rec.Budget.ActualCostUSD, rec.Budget.RequestMaxUSD))
		}
		tenant := rec.Request.TenantID
		if tenant == "" {
			tenant = "tenant-demo"
		}
		spendByTenant[tenant] = domain.RoundMoney(spendByTenant[tenant] + rec.Budget.ActualCostUSD)

		// 故障降级证据链：存在 R-FAULT 规则时，必须有带 MockError 的候选轨迹。
		hasFaultRule := false
		for _, r := range rec.TriggeredRules {
			if r.RuleID == "R-FAULT-01" {
				hasFaultRule = true
			}
		}
		if hasFaultRule {
			hasFaultTrace := false
			for _, c := range rec.Candidates {
				if c.MockError != nil {
					hasFaultTrace = true
				}
			}
			if !hasFaultTrace {
				rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 声明了故障降级但候选轨迹中没有 mock 故障证据", rec.ID))
			}
		}

	case domain.StatusDenied:
		rep.Denied++
		if rec.HTTPStatus != 403 || rec.Boundary == nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 为边界拒绝但 HTTP=%d 或缺少 boundary 详情", rec.ID, rec.HTTPStatus))
		}
		if rec.Response != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 边界拒绝不应产生 mock 响应", rec.ID))
		}
		if rec.Request.ForceModel == "" {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 边界拒绝应来自 force_model", rec.ID))
		}
		var forced *domain.CandidateTrace
		for i := range rec.Candidates {
			if rec.Candidates[i].ModelID == rec.Request.ForceModel {
				forced = &rec.Candidates[i]
			}
		}
		if forced == nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 候选表缺少被强制模型 %s", rec.ID, rec.Request.ForceModel))
		} else {
			hardBlocked := false
			for _, g := range forced.Gates {
				if !g.Passed && (g.Gate == "role" || g.Gate == "safety" || g.Gate == "enabled") {
					hardBlocked = true
				}
			}
			if !hardBlocked {
				rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 强制模型 %s 没有硬边界拦截证据却被拒绝", rec.ID, rec.Request.ForceModel))
			}
		}

	case domain.StatusNoCandidate:
		rep.NoCandidate++
		if rec.Response != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 无候选状态不应有 mock 响应", rec.ID))
		}

	case domain.StatusBadRequest:
		rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 为 bad_request（%s）；正常 demo/API 流程不应产生此类落盘记录", rec.ID, rec.ReasonCode))

	default:
		rep.Errors = append(rep.Errors, fmt.Sprintf("记录 %s 未知状态 %q", rec.ID, rec.Status))
	}
}
