package usage

import (
	"bytes"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ExportRequest struct {
	TenantID string  `json:"tenantId"`
	Period   Period  `json:"period"`
	Filters  Filters `json:"filters"`
	Kind     string  `json:"kind"`
}

func (s *Store) CreateExport(req ExportRequest) (ExportRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.TenantID == "" {
		return ExportRecord{}, fmt.Errorf("缺少租户")
	}
	filters := NormalizeFilters(req.Filters)
	generatedAt := s.now().UTC()
	caliber, err := selectCaliber(s.calibers, generatedAt)
	if err != nil {
		return ExportRecord{}, err
	}
	start, end, err := req.Period.bounds()
	if err != nil {
		return ExportRecord{}, err
	}
	base := latestMatchingExport(s.exports, req.TenantID, req.Period, filters)
	pending := pendingLate(s.late, req.TenantID, req.Period, filters, generatedAt, base)

	kind := strings.TrimSpace(req.Kind)
	if kind == "" || kind == "auto" {
		if base != nil && len(pending) > 0 {
			kind = KindSupplement
		} else {
			kind = KindStandard
		}
	}
	var included []Event
	var lateIncluded []Event
	switch kind {
	case KindSupplement:
		if base == nil {
			return ExportRecord{}, ErrNoBaseExport
		}
		if len(pending) == 0 {
			return ExportRecord{}, ErrNoSupplementData
		}
		included = make([]Event, 0, len(pending))
		for _, e := range pending {
			if !e.ReceivedAt.After(generatedAt) {
				included = append(included, e.clone())
			}
		}
		lateIncluded = append([]Event(nil), included...)
		if len(included) == 0 {
			return ExportRecord{}, ErrNoSupplementData
		}
	case KindStandard:
		included = make([]Event, 0, len(s.usage)+len(s.late))
		for _, e := range s.usage {
			if tenantPeriodFilter(e, req.TenantID, start, end, filters) {
				included = append(included, e.clone())
			}
		}
		for _, e := range s.late {
			if tenantPeriodFilter(e, req.TenantID, start, end, filters) && !e.ReceivedAt.After(generatedAt) {
				included = append(included, e.clone())
				lateIncluded = append(lateIncluded, e.clone())
			}
		}
	default:
		return ExportRecord{}, fmt.Errorf("不支持的导出版本类型 %q", kind)
	}
	sort.Slice(included, func(i, j int) bool {
		if included[i].OccurredAt.Equal(included[j].OccurredAt) {
			return included[i].ID < included[j].ID
		}
		return included[i].OccurredAt.Before(included[j].OccurredAt)
	})
	aggregate, err := aggregateEvents(req.TenantID, included, req.Period, filters, caliber.Rates)
	if err != nil {
		return ExportRecord{}, err
	}
	version := nextVersion(s.exports, req.TenantID, req.Period, filters)
	baseID := ""
	if kind == KindSupplement {
		baseID = base.ID
	}
	snapshot := snapshotCaliber(caliber, generatedAt)
	lateSummary := makeLateSummary(lateIncluded)
	sourceIDs := make([]string, 0, len(included))
	for _, e := range included {
		sourceIDs = append(sourceIDs, e.ID)
	}
	doc := ExportDocument{
		Schema:         "usage-export/v1",
		ExportID:       "",
		Kind:           kind,
		Version:        version,
		BaseExportID:   baseID,
		Tenant:         TenantInfoFor(req.TenantID),
		GeneratedAt:    generatedAt,
		Period:         req.Period,
		Filters:        filters,
		Caliber:        snapshot,
		LateData:       lateSummary,
		EventCount:     len(included),
		Summary:        aggregate.Summary,
		Rows:           aggregate.Rows,
		SourceEventIDs: sourceIDs,
	}
	return s.persistExport(doc, generatedAt)
}

func tenantPeriodFilter(e Event, tenantID string, start, end time.Time, filters Filters) bool {
	return e.TenantID == tenantID && withinPeriod(e, start, end) && matchesFilters(e, filters)
}

func latestMatchingExport(records []ExportRecord, tenantID string, period Period, filters Filters) *ExportRecord {
	var latest *ExportRecord
	for i := range records {
		r := &records[i]
		if r.TenantID != tenantID || !r.Period.Matches(period) || NormalizeFilters(r.Filters) != filters {
			continue
		}
		if latest == nil || r.GeneratedAt.After(latest.GeneratedAt) ||
			(r.GeneratedAt.Equal(latest.GeneratedAt) && r.Version > latest.Version) {
			copy := cloneExportRecord(*r)
			latest = &copy
		}
	}
	return latest
}

func pendingLate(events []Event, tenantID string, period Period, filters Filters, at time.Time, base *ExportRecord) []Event {
	if base == nil {
		return nil
	}
	start, end, err := period.bounds()
	if err != nil {
		return nil
	}
	result := make([]Event, 0)
	for _, e := range events {
		if !tenantPeriodFilter(e, tenantID, start, end, filters) {
			continue
		}
		if !e.Late || !e.ReceivedAt.After(base.GeneratedAt) || e.ReceivedAt.After(at) {
			continue
		}
		result = append(result, e.clone())
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].ReceivedAt.Equal(result[j].ReceivedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].ReceivedAt.Before(result[j].ReceivedAt)
	})
	return result
}

func PendingLateEvents(snapshot DataSnapshot, period Period, filters Filters, at time.Time) []Event {
	base := latestMatchingExport(snapshot.Exports, snapshot.Tenant.ID, period, NormalizeFilters(filters))
	return pendingLate(snapshot.Late, snapshot.Tenant.ID, period, NormalizeFilters(filters), at, base)
}

func nextVersion(records []ExportRecord, tenantID string, period Period, filters Filters) int {
	maxVersion := 0
	for _, r := range records {
		if r.TenantID == tenantID && r.Period.Matches(period) && NormalizeFilters(r.Filters) == filters {
			if r.Version > maxVersion {
				maxVersion = r.Version
			}
		}
	}
	return maxVersion + 1
}

func makeLateSummary(events []Event) LateDataSummary {
	summary := LateDataSummary{Events: make([]LateEvent, 0, len(events))}
	for _, e := range events {
		summary.EventCount++
		summary.Events = append(summary.Events, LateEvent{
			ID:             e.ID,
			OccurredAt:     e.OccurredAt,
			ReceivedAt:     e.ReceivedAt,
			Function:       e.Function,
			Model:          e.Model,
			Calls:          e.Calls,
			CachedTokens:   e.CachedTokens,
			ToolCostMicros: e.ToolCostMicros,
		})
	}
	return summary
}

func (s *Store) persistExport(doc ExportDocument, generatedAt time.Time) (ExportRecord, error) {
	for attempt := 0; attempt < 6; attempt++ {
		id := newExportID(generatedAt, doc.Version)
		doc.ExportID = id
		jsonRelative := filepath.ToSlash(filepath.Join("exports", id+".json"))
		csvRelative := filepath.ToSlash(filepath.Join("exports", id+".csv"))
		jsonPath := filepath.Join(s.root, filepath.FromSlash(jsonRelative))
		csvPath := filepath.Join(s.root, filepath.FromSlash(csvRelative))
		jsonData, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return ExportRecord{}, err
		}
		jsonData = append(jsonData, '\n')
		csvData := renderCSV(doc)
		if err := writeBytesExclusive(jsonPath, jsonData); err != nil {
			if os.IsExist(err) {
				continue
			}
			return ExportRecord{}, err
		}
		if err := writeBytesExclusive(csvPath, csvData); err != nil {
			os.Remove(jsonPath)
			if os.IsExist(err) {
				continue
			}
			return ExportRecord{}, err
		}
		record := ExportRecord{
			ID:             id,
			TenantID:       doc.Tenant.ID,
			Kind:           doc.Kind,
			Version:        doc.Version,
			Period:         doc.Period,
			Filters:        doc.Filters,
			GeneratedAt:    doc.GeneratedAt,
			CaliberVersion: doc.Caliber.Version,
			CaliberBoundAt: doc.Caliber.BoundAt,
			BaseExportID:   doc.BaseExportID,
			LateEventCount: doc.LateData.EventCount,
			LateEventIDs:   append([]string(nil), lateIDs(doc.LateData)...),
			EventCount:     doc.EventCount,
			Summary:        doc.Summary,
			JSONFile:       jsonRelative,
			CSVFile:        csvRelative,
		}
		s.exports = append(s.exports, record)
		if err := s.saveIndex(); err != nil {
			s.exports = s.exports[:len(s.exports)-1]
			os.Remove(jsonPath)
			os.Remove(csvPath)
			return ExportRecord{}, err
		}
		return cloneExportRecord(record), nil
	}
	return ExportRecord{}, errorsNewCollision()
}

func errorsNewCollision() error {
	return fmt.Errorf("无法分配唯一导出文件名")
}

func lateIDs(summary LateDataSummary) []string {
	ids := make([]string, 0, len(summary.Events))
	for _, e := range summary.Events {
		ids = append(ids, e.ID)
	}
	return ids
}

func newExportID(at time.Time, version int) string {
	random := make([]byte, 3)
	_, _ = rand.Read(random)
	return fmt.Sprintf("ue_%s_v%d_%s", at.UTC().Format("20060102T150405"), version, hex.EncodeToString(random))
}

func (s *Store) saveIndex() error {
	payload := ExportIndexFile{
		Schema:    "usage-export-index/v1",
		UpdatedAt: s.now().UTC(),
		Exports:   s.exports,
	}
	return writeJSONAtomic(filepath.Join(s.root, "exports", "index.json"), payload, 0o644)
}

func writeBytesExclusive(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		os.Remove(path)
		return err
	}
	return file.Close()
}

func renderCSV(doc ExportDocument) []byte {
	var buffer bytes.Buffer
	write := func(line string) {
		buffer.WriteString(line)
		buffer.WriteByte('\n')
	}
	write("# 客户用量导出")
	write("# 租户: " + doc.Tenant.Name + " (" + doc.Tenant.ID + ")")
	write("# 导出ID: " + doc.ExportID)
	write(fmt.Sprintf("# 版本类型: %s v%d", kindLabel(doc.Kind), doc.Version))
	if doc.BaseExportID != "" {
		write("# 基准导出: " + doc.BaseExportID)
	}
	write("# 生成时点: " + doc.GeneratedAt.UTC().Format(time.RFC3339Nano))
	write("# 统计区间: " + doc.Period.From + " ~ " + doc.Period.To + " (" + doc.Period.Timezone + ")")
	write("# 功能筛选: " + FunctionLabel(doc.Filters.Function))
	write("# 模型筛选: " + filterLabel(doc.Filters.Model))
	write("# 口径版本: " + doc.Caliber.Version + " · " + doc.Caliber.Label)
	write("# 口径生效时间: " + doc.Caliber.EffectiveFrom.Format(time.RFC3339))
	write("# 口径绑定时点: " + doc.Caliber.BoundAt.UTC().Format(time.RFC3339Nano))
	write("# 口径选择规则: " + doc.Caliber.SelectionRule)
	ruleKeys := make([]string, 0, len(doc.Caliber.Rules))
	for key := range doc.Caliber.Rules {
		ruleKeys = append(ruleKeys, key)
	}
	sort.Strings(ruleKeys)
	for _, key := range ruleKeys {
		write("# 口径-" + key + ": " + doc.Caliber.Rules[key])
	}
	write(fmt.Sprintf("# 迟到数据: %d 条", doc.LateData.EventCount))
	if doc.BaseExportID != "" {
		write("# 说明: 本补充版本仅包含基准导出生成后到达的迟到数据，历史导出文件未被替换。")
	}
	write(fmt.Sprintf("# 合计: 调用 %d 次, 输入Token %d, 输出Token %d, 缓存Token %d, 工具费用 %s 元, 总费用 %s 元",
		doc.Summary.Calls, doc.Summary.InputTokens, doc.Summary.OutputTokens,
		doc.Summary.CachedTokens, formatMoney(doc.Summary.ToolCostMicros),
		formatMoney(doc.Summary.TotalCostMicros)))
	write("#")

	writer := csv.NewWriter(&buffer)
	header := []string{
		"日期", "功能", "功能标识", "模型", "调用次数",
		"输入Token", "输出Token", "总Token", "缓存命中Token", "工具调用次数",
		"调用费用(元)", "Token费用(元)", "缓存费用(元)", "工具费用(元)", "总费用(元)",
	}
	_ = writer.Write(header)
	for _, row := range doc.Rows {
		_ = writer.Write([]string{
			row.Date,
			row.FunctionName,
			row.Function,
			row.Model,
			strconv.FormatInt(row.Calls, 10),
			strconv.FormatInt(row.InputTokens, 10),
			strconv.FormatInt(row.OutputTokens, 10),
			strconv.FormatInt(row.TotalTokens, 10),
			strconv.FormatInt(row.CachedTokens, 10),
			strconv.FormatInt(row.ToolCalls, 10),
			formatMoney(row.CallCostMicros),
			formatMoney(row.TokenCostMicros),
			formatMoney(row.CacheCostMicros),
			formatMoney(row.ToolCostMicros),
			formatMoney(row.TotalCostMicros),
		})
	}
	writer.Flush()
	return buffer.Bytes()
}

func kindLabel(kind string) string {
	if kind == KindSupplement {
		return "迟到补充"
	}
	return "标准"
}

func filterLabel(value string) string {
	if value == "" || value == "all" {
		return "全部模型"
	}
	return value
}

func formatMoney(micros int64) string {
	negative := micros < 0
	if negative {
		micros = -micros
	}
	cents := (micros + 5000) / 10000
	value := fmt.Sprintf("%d.%02d", cents/100, cents%100)
	if negative {
		return "-" + value
	}
	return value
}
