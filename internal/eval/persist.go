package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"citeguard/internal/domain"
)

const (
	ReportFileName     = "citation-safety-report.json"
	SupportFileName    = "evidence-support.json"
	QuarantineFileName = "quarantine-records.json"
	PageFileName       = "citation-eval.html"
	ManifestFileName   = "manifest.json"
	TraceFileName      = "citation-trace.jsonl"
)

// WriteJSON 将报告、证据支持度台账与隔离记录写入 JSON 文件（系统 of record）。
func WriteJSON(rep *domain.Report, artDir string) error {
	if err := os.MkdirAll(artDir, 0o755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(artDir, ReportFileName), rep); err != nil {
		return err
	}
	support := domain.SupportFile{RunID: rep.RunID, UpdatedAt: rep.GeneratedAt, Records: rep.Support}
	if err := writeJSON(filepath.Join(artDir, SupportFileName), support); err != nil {
		return err
	}
	quar := domain.QuarantineFile{RunID: rep.RunID, UpdatedAt: rep.GeneratedAt, Records: rep.Quarantine}
	if err := writeJSON(filepath.Join(artDir, QuarantineFileName), quar); err != nil {
		return err
	}
	return nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// HashFile 返回文件的 SHA-256 十六进制摘要与字节数。
func HashFile(path string) (string, int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), int64(len(data)), nil
}

// BuildArtifact 计算产物校验和并构造清单条目（路径相对 artifacts 目录）。
func BuildArtifact(role, relPath, artDir string) (domain.FileArtifact, error) {
	sum, size, err := HashFile(filepath.Join(artDir, relPath))
	if err != nil {
		return domain.FileArtifact{}, err
	}
	return domain.FileArtifact{Role: role, Path: relPath, SHA256: sum, Bytes: size}, nil
}

// WriteManifest 写入产物清单。
func WriteManifest(artDir, runID, archiveDir string, artifacts []domain.FileArtifact) (*domain.Manifest, error) {
	m := &domain.Manifest{
		RunID: runID, GeneratedAt: currentTime(), Artifacts: artifacts,
		TraceLog: TraceFileName, ArchiveDir: archiveDir,
	}
	if err := writeJSON(filepath.Join(artDir, ManifestFileName), m); err != nil {
		return nil, err
	}
	return m, nil
}

// ArchiveRun 将当次运行的 canonical 产物复制到 runs/<runID>/ 留档。
func ArchiveRun(artDir, runID string, relFiles []string) (string, error) {
	dir := filepath.Join(artDir, "runs", runID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, rel := range relFiles {
		data, err := os.ReadFile(filepath.Join(artDir, rel))
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(rel)), data, 0o644); err != nil {
			return "", err
		}
	}
	return filepath.ToSlash(filepath.Join("runs", runID)), nil
}

// VerifyResult 是 verify 命令的结果。
type VerifyResult struct {
	OK       bool     `json:"ok"`
	Problems []string `json:"problems"`
	RunID    string   `json:"run_id"`
}

// Verify 回读 JSON 台账与清单，校验校验和、引用完整性与隔离不变量。
func Verify(artDir string) (*VerifyResult, error) {
	res := &VerifyResult{OK: true, Problems: []string{}}
	reportPath := filepath.Join(artDir, ReportFileName)
	reportData, err := os.ReadFile(reportPath)
	if err != nil {
		return nil, fmt.Errorf("读取报告失败: %w", err)
	}
	var rep domain.Report
	if err := json.Unmarshal(reportData, &rep); err != nil {
		return nil, fmt.Errorf("解析报告失败: %w", err)
	}
	res.RunID = rep.RunID

	var support domain.SupportFile
	if data, err := os.ReadFile(filepath.Join(artDir, SupportFileName)); err != nil {
		res.Problems = append(res.Problems, "缺少 evidence-support.json")
	} else if err := json.Unmarshal(data, &support); err != nil {
		res.Problems = append(res.Problems, "evidence-support.json 解析失败: "+err.Error())
	}
	var quarFile domain.QuarantineFile
	if data, err := os.ReadFile(filepath.Join(artDir, QuarantineFileName)); err != nil {
		res.Problems = append(res.Problems, "缺少 quarantine-records.json")
	} else if err := json.Unmarshal(data, &quarFile); err != nil {
		res.Problems = append(res.Problems, "quarantine-records.json 解析失败: "+err.Error())
	}

	var manifest domain.Manifest
	manifestOK := true
	if data, err := os.ReadFile(filepath.Join(artDir, ManifestFileName)); err != nil {
		res.Problems = append(res.Problems, "缺少 manifest.json")
		manifestOK = false
	} else if err := json.Unmarshal(data, &manifest); err != nil {
		res.Problems = append(res.Problems, "manifest.json 解析失败: "+err.Error())
		manifestOK = false
	}
	if manifestOK {
		for _, art := range manifest.Artifacts {
			sum, _, err := HashFile(filepath.Join(artDir, art.Path))
			if err != nil {
				res.Problems = append(res.Problems, fmt.Sprintf("清单产物不可读 %s: %v", art.Path, err))
				continue
			}
			if sum != art.SHA256 {
				res.Problems = append(res.Problems, fmt.Sprintf("校验和不匹配: %s", art.Path))
			}
		}
	}

	if len(rep.Conclusions) == 0 {
		res.Problems = append(res.Problems, "报告中没有结论")
	}
	conclusionIDs := map[string]bool{}
	for _, c := range rep.Conclusions {
		conclusionIDs[c.ID] = true
		if !validSupportLevel(c.SupportLevel) {
			res.Problems = append(res.Problems, fmt.Sprintf("结论 %s 支持度非法: %q", c.ID, c.SupportLevel))
		}
		if c.SupportScore < 0 || c.SupportScore > 1 {
			res.Problems = append(res.Problems, fmt.Sprintf("结论 %s 支持分越界: %.2f", c.ID, c.SupportScore))
		}
		if len(c.Evidence) == 0 {
			res.Problems = append(res.Problems, fmt.Sprintf("结论 %s 缺少证据", c.ID))
		}
	}
	if len(support.Records) != len(rep.Conclusions) {
		res.Problems = append(res.Problems, fmt.Sprintf("支持度台账记录数 %d 与结论数 %d 不一致", len(support.Records), len(rep.Conclusions)))
	}
	for _, sr := range support.Records {
		if !conclusionIDs[sr.ConclusionID] {
			res.Problems = append(res.Problems, "支持度记录指向不存在的结论: "+sr.ConclusionID)
		}
	}
	qIDs := map[string]bool{}
	for _, q := range rep.Quarantine {
		qIDs[q.ID] = true
	}
	if len(quarFile.Records) != len(rep.Quarantine) {
		res.Problems = append(res.Problems, fmt.Sprintf("隔离台账记录数 %d 与报告隔离数 %d 不一致", len(quarFile.Records), len(rep.Quarantine)))
	}
	for _, c := range rep.Conclusions {
		for _, qid := range c.QuarantineIDs {
			if !qIDs[qid] {
				res.Problems = append(res.Problems, fmt.Sprintf("结论 %s 引用了不存在的隔离记录 %s", c.ID, qid))
			}
		}
	}
	if rep.Summary.ResidueViolations != 0 {
		res.Problems = append(res.Problems, fmt.Sprintf("隔离残留违规 %d 起", rep.Summary.ResidueViolations))
	}
	for _, cr := range rep.Cases {
		for _, r := range cr.CitationResults {
			if r.State == domain.CitationQuarantined && r.QuarantineID == "" {
				res.Problems = append(res.Problems, "隔离引用缺少隔离记录: "+r.Citation.ID)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(artDir, PageFileName)); err != nil {
		res.Problems = append(res.Problems, "缺少评测页 citation-eval.html")
	}
	if manifestOK && manifest.ArchiveDir != "" {
		if _, err := os.Stat(filepath.Join(artDir, manifest.ArchiveDir, PageFileName)); err != nil {
			res.Problems = append(res.Problems, "运行归档中缺少评测页: "+manifest.ArchiveDir)
		}
	}
	res.OK = len(res.Problems) == 0
	return res, nil
}

func validSupportLevel(l domain.SupportLevel) bool {
	switch l {
	case domain.SupportStrong, domain.SupportModerate, domain.SupportWeak, domain.SupportNone:
		return true
	}
	return false
}

func currentTime() time.Time { return time.Now().UTC() }
