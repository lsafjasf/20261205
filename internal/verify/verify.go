// Package verify checks a generated audit data directory: it loads the
// event/deletion JSON, walks every export version, verifies bundle
// checksums, manifest masking records and incremental-range
// continuity. It powers the `audit-export verify` CLI and the demo's
// final self-check.
package verify

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"audit-export/internal/atomicx"
	"audit-export/internal/audit"
)

// CheckItem is one verification assertion.
type CheckItem struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// Report is the full verification result.
type Report struct {
	DataDir string      `json:"data_dir"`
	OK      bool        `json:"ok"`
	Checks  []CheckItem `json:"checks"`
}

func (r *Report) add(name string, ok bool, detail string) {
	r.Checks = append(r.Checks, CheckItem{Name: name, OK: ok, Detail: detail})
	if !ok {
		r.OK = false
	}
}

// Check runs all assertions against dataDir.
func Check(dataDir string) (*Report, error) {
	report := &Report{DataDir: dataDir, OK: true}

	eventsPath := filepath.Join(dataDir, "events.json")
	var events []audit.Event
	if err := atomicx.ReadJSON(eventsPath, &events); err != nil {
		report.add("events.json 可读", false, err.Error())
		return report, nil
	}
	report.add("events.json 可读", true, fmt.Sprintf("%d 条事件，最大 seq=%d", len(events), maxSeq(events)))

	deletionsPath := filepath.Join(dataDir, "deletions.json")
	var deletions []audit.DeletionRecord
	if atomicx.FileExists(deletionsPath) {
		if err := atomicx.ReadJSON(deletionsPath, &deletions); err != nil {
			report.add("deletions.json 可读", false, err.Error())
		} else {
			applied, rejected := 0, 0
			for _, d := range deletions {
				if d.Status == "applied" {
					applied++
				} else {
					rejected++
				}
			}
			report.add("deletions.json 台账", true, fmt.Sprintf("%d 条请求（applied=%d rejected=%d）", len(deletions), applied, rejected))
		}
	} else {
		report.add("deletions.json 台账", true, "无删除记录")
	}

	ledgerPath := filepath.Join(dataDir, "export_ledger.json")
	var receipts []audit.ExportReceipt
	if err := atomicx.ReadJSON(ledgerPath, &receipts); err != nil {
		report.add("export_ledger.json 可读", false, err.Error())
		return report, nil
	}
	if len(receipts) == 0 {
		report.add("导出版本非空", false, "ledger 中没有导出记录")
		return report, nil
	}
	report.add("导出版本数量", true, fmt.Sprintf("%d 个版本：%s", len(receipts), versionList(receipts)))

	byID := make(map[string]audit.ExportReceipt, len(receipts))
	for _, rc := range receipts {
		byID[rc.ExportID] = rc
	}

	for _, rc := range receipts {
		dir := filepath.Join(dataDir, rc.Files.Directory)
		for _, rel := range []string{"bundle.json", "manifest.json", "receipt.json"} {
			path := filepath.Join(dir, rel)
			if atomicx.FileExists(path) {
				report.add(fmt.Sprintf("%s/%s 存在", rc.ExportID, rel), true, path)
			} else {
				report.add(fmt.Sprintf("%s/%s 存在", rc.ExportID, rel), false, "missing "+path)
			}
		}

		var manifest audit.Manifest
		if err := atomicx.ReadJSON(filepath.Join(dir, "manifest.json"), &manifest); err != nil {
			report.add(rc.ExportID+" manifest 可解析", false, err.Error())
			continue
		}
		report.add(rc.ExportID+" manifest 版本一致", manifest.Version == rc.Version && manifest.ExportID == rc.ExportID,
			fmt.Sprintf("manifest v%d / receipt v%d", manifest.Version, rc.Version))

		bundleBytes, err := os.ReadFile(filepath.Join(dir, "bundle.json"))
		if err != nil {
			report.add(rc.ExportID+" bundle 校验", false, err.Error())
			continue
		}
		sum := sha256.Sum256(bundleBytes)
		actual := "sha256:" + hex.EncodeToString(sum[:])
		report.add(rc.ExportID+" bundle SHA256 一致", actual == rc.BundleSHA256 && actual == manifest.BundleSHA256,
			"receipt/manifest 与磁盘 bundle 哈希匹配")

		m := manifest.Masking
		report.add(rc.ExportID+" 脱敏字段已留存", len(m.MaskedFieldNames) > 0 && m.HashAlgorithm != "",
			fmt.Sprintf("字段=%s 出现=%d 关联组=%d 算法=%s",
				strings.Join(m.MaskedFieldNames, ","), m.MaskedOccurrences, len(m.CorrelationKeys), m.HashAlgorithm))

		if rc.Mode == "incremental" {
			base, ok := byID[rc.Range.BaseExportID]
			if !ok {
				report.add(rc.ExportID+" 增量基准存在", false, "base "+rc.Range.BaseExportID+" 不在台账")
			} else {
				okRange := rc.Range.AfterSeq == base.Range.ThroughSeq && rc.Range.ThroughSeq > rc.Range.AfterSeq
				report.add(rc.ExportID+" 增量范围衔接基准", okRange,
					fmt.Sprintf("(%d,%d] 接 %s 的 through=%d", rc.Range.AfterSeq, rc.Range.ThroughSeq, base.ExportID, base.Range.ThroughSeq))
			}
		} else {
			report.add(rc.ExportID+" 全量范围", rc.Range.AfterSeq == 0,
				fmt.Sprintf("(0,%d] 事件=%d 链=%d", rc.Range.ThroughSeq, rc.Range.EventCount, rc.ChainCount))
		}
	}

	return report, nil
}

func maxSeq(events []audit.Event) int64 {
	var max int64
	for _, ev := range events {
		if ev.Seq > max {
			max = ev.Seq
		}
	}
	return max
}

func versionList(receipts []audit.ExportReceipt) string {
	parts := make([]string, 0, len(receipts))
	for _, rc := range receipts {
		parts = append(parts, fmt.Sprintf("v%d(%s,seq<= %d)", rc.Version, rc.Mode, rc.Range.ThroughSeq))
	}
	return strings.Join(parts, " ")
}

// Format renders the report as plain text for the CLI.
func Format(report *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "校验目录: %s\n", report.DataDir)
	for _, c := range report.Checks {
		mark := "PASS"
		if !c.OK {
			mark = "FAIL"
		}
		fmt.Fprintf(&b, "  [%s] %s", mark, c.Name)
		if c.Detail != "" {
			fmt.Fprintf(&b, " — %s", c.Detail)
		}
		b.WriteByte('\n')
	}
	if report.OK {
		b.WriteString("结果: 全部校验通过 ✅\n")
	} else {
		b.WriteString("结果: 存在校验失败 ❌\n")
	}
	return b.String()
}
