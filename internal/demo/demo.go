package demo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"audit-export/internal/atomicx"
	"audit-export/internal/audit"
	"audit-export/internal/chain"
	"audit-export/internal/delete"
	"audit-export/internal/export"
	"audit-export/internal/mask"
	"audit-export/internal/mockdata"
	"audit-export/internal/page"
	"audit-export/internal/policy"
	"audit-export/internal/store"
	"audit-export/internal/verify"
)

// Run executes the end-to-end scenario and returns its summary.
func Run(ctx context.Context, opts Options) (*Summary, error) {
	if opts.DataDir == "" {
		opts.DataDir = "artifacts/audit"
	}
	if opts.ConfigDir == "" {
		opts.ConfigDir = "configs"
	}
	summary := &Summary{DataDir: opts.DataDir}

	if err := os.RemoveAll(opts.DataDir); err != nil {
		return summary, fmt.Errorf("reset data dir: %w", err)
	}
	if err := os.MkdirAll(opts.DataDir, 0o755); err != nil {
		return summary, fmt.Errorf("create data dir: %w", err)
	}

	maskPolicy, err := mask.LoadPolicyFile(filepath.Join(opts.ConfigDir, "masking_policy.json"))
	if err != nil {
		maskPolicy = mask.DefaultPolicy()
		summary.Notes = append(summary.Notes, "未找到脱敏策略文件，使用内置默认策略")
	}
	delPolicy, err := policy.LoadDeletionConfig(filepath.Join(opts.ConfigDir, "deletion_policy.json"))
	if err != nil {
		delPolicy = policy.DefaultDeletionConfig()
		summary.Notes = append(summary.Notes, "未找到删除策略文件，使用内置白名单")
	}
	if _, err := policy.LoadRBACConfig(filepath.Join(opts.ConfigDir, "rbac.json")); err != nil {
		summary.Notes = append(summary.Notes, "未找到 rbac.json，HTTP 服务将使用内置角色")
	}

	st, err := store.Open(opts.DataDir)
	if err != nil {
		return summary, err
	}
	seed := mockdata.SeedEvents()
	if err := st.Seed(seed); err != nil {
		return summary, err
	}
	summary.InitialEvents = len(seed)

	mockBase, shutdownMock, err := startMockServer()
	if err != nil {
		return summary, err
	}
	defer shutdownMock()
	summary.MockURL = mockBase

	mockClient := mockdata.NewHTTPClient(mockBase)
	samples, err := mockClient.AnomalySamples(ctx)
	if err != nil {
		return summary, fmt.Errorf("fetch anomaly samples from local mock: %w", err)
	}
	summary.MockSamples = len(samples)
	if len(samples) != 3 {
		return summary, fmt.Errorf("expected 3 mock anomaly samples, got %d", len(samples))
	}

	masker := mask.New(maskPolicy)
	ledger, err := export.OpenLedger(opts.DataDir)
	if err != nil {
		return summary, err
	}
	creator := export.NewCreator(opts.DataDir, st, masker, ledger)
	creator.PolicyFile = filepath.Join(opts.ConfigDir, "masking_policy.json")
	creator.Provider = mockClient

	// v1 snapshot hook: new chain arrives during export.
	var hookErr error
	creator.Hooks.AfterWatermark = func(audit.Watermark) {
		for _, ev := range mockdata.IncrementalChain() {
			if _, appendErr := st.Append(ev); appendErr != nil {
				hookErr = appendErr
				return
			}
		}
	}
	receipt1, bundle1, err := creator.Create(ctx, export.CreateRequest{
		Mode: "full", Actor: audit.ActorRef{ID: "demo-admin", Role: "admin"},
		Note: "初始全量版本；快照后到达的 chain-req-1005 不属于本版本范围",
	})
	if err != nil {
		return summary, err
	}
	if hookErr != nil {
		return summary, hookErr
	}
	summary.InjectedEvents = len(mockdata.IncrementalChain())
	if receipt1.Range.ThroughSeq != int64(summary.InitialEvents) ||
		receipt1.Range.EventCount != summary.InitialEvents {
		return summary, fmt.Errorf("v1 range mismatch: through=%d count=%d want %d",
			receipt1.Range.ThroughSeq, receipt1.Range.EventCount, summary.InitialEvents)
	}

	creator.Hooks = export.Hooks{}
	receipt2, bundle2, err := creator.Create(ctx, export.CreateRequest{
		Mode: "incremental", BaseExportID: receipt1.ExportID,
		Actor: audit.ActorRef{ID: "demo-auditor", Role: "auditor"},
		Note:  "导出期间新事件形成 chain-req-1005，生成增量版本",
	})
	if err != nil {
		return summary, err
	}
	if receipt2.Range.AfterSeq != receipt1.Range.ThroughSeq ||
		receipt2.Range.ThroughSeq != receipt1.Range.ThroughSeq+int64(summary.InjectedEvents) ||
		receipt2.Range.EventCount != summary.InjectedEvents {
		return summary, fmt.Errorf("v2 incremental range mismatch: %+v", receipt2.Range)
	}

	deletions, err := runDeletionScenarios(delete.New(st, delPolicy), st, summary)
	if err != nil {
		return summary, err
	}
	summary.Deletions = deletions

	receipt3, bundle3, err := creator.Create(ctx, export.CreateRequest{
		Mode: "full", Actor: audit.ActorRef{ID: "demo-admin", Role: "admin"},
		Note: "删除请求处置后的全量版本：被白名单移除的字段在新导出中不再出现",
	})
	if err != nil {
		return summary, err
	}
	summary.FinalEvents = len(st.List())

	pagePath1 := filepath.Join(receipt1.Files.Directory, "audit-page.html")
	if err := page.WriteReceiptPage(filepath.Join(opts.DataDir, pagePath1), page.ReceiptData{
		Receipt: receipt1, Bundle: bundle1, PrincipalID: "demo-admin", PrincipalRole: "admin",
	}); err != nil {
		return summary, fmt.Errorf("write receipt page: %w", err)
	}
	summary.Versions = append(summary.Versions,
		versionInfo(receipt1, bundle1, pagePath1),
		versionInfo(receipt2, bundle2, ""),
		versionInfo(receipt3, bundle3, ""))

	overviewPath := "audit-overview.html"
	currentChains := chain.Aggregate(masker.MaskEvents(st.List()), samples)
	anomalousCount := 0
	for _, ch := range currentChains {
		if ch.HasAnomaly {
			anomalousCount++
		}
	}
	overviewData := page.OverviewData{
		Title: "操作审计总览", GeneratedAt: time.Now().UTC(),
		PrincipalID: "demo-admin", PrincipalRole: "admin",
		Chains:         currentChains,
		Samples:        samples,
		Deletions:      st.Deletions(),
		EventCount:     len(st.List()),
		AnomalousCount: anomalousCount,
	}
	if err := page.WriteOverviewPage(filepath.Join(opts.DataDir, overviewPath), overviewData); err != nil {
		return summary, fmt.Errorf("write overview page: %w", err)
	}

	summary.Artifacts = []string{
		filepath.Join(opts.DataDir, "events.json"),
		filepath.Join(opts.DataDir, "deletions.json"),
		filepath.Join(opts.DataDir, "export_ledger.json"),
		filepath.Join(opts.DataDir, receipt1.Files.Manifest),
		filepath.Join(opts.DataDir, receipt1.Files.Bundle),
		filepath.Join(opts.DataDir, receipt2.Files.Manifest),
		filepath.Join(opts.DataDir, receipt3.Files.Manifest),
		filepath.Join(opts.DataDir, pagePath1),
		filepath.Join(opts.DataDir, overviewPath),
	}
	if err := atomicx.WriteJSON(filepath.Join(opts.DataDir, "demo-summary.json"), summary); err != nil {
		return summary, err
	}

	report, err := verify.Check(opts.DataDir)
	if err != nil {
		return summary, err
	}
	summary.Verify = report
	if err := atomicx.WriteJSON(filepath.Join(opts.DataDir, "verify-report.json"), report); err != nil {
		return summary, err
	}
	summary.Notes = append(summary.Notes,
		"v1 全量范围 (0,17]；快照后注入的 chain-req-1005（seq 18-21）由 v2 增量 (17,21] 覆盖",
		"脱敏使用 HMAC-SHA256 确定性哈希，同一 api_key/邮箱/手机号跨事件跨链哈希一致",
		"删除仅允许白名单字段；含 payload.api_key/event_id 的请求整单拒绝且零改动",
		"审计页路由 /receipts/export-v1 受 audit:view 保护，demo 同时落盘 audit-page.html",
	)
	if !report.OK {
		return summary, fmt.Errorf("artifact verification failed; see %s",
			filepath.Join(opts.DataDir, "verify-report.json"))
	}
	return summary, nil
}
