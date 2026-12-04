package irrev

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// RequiredFieldsFor 返回每类风险必须进入精确确认范围的字段。
func RequiredFieldsFor(r Risk) []string {
	switch r {
	case RiskDelete:
		return []string{"paths", "recursive"}
	case RiskPayment:
		return []string{"payee", "amount_minor", "currency", "order_id", "idempotency_key"}
	case RiskOutbound:
		return []string{"endpoint", "data_fields"}
	case RiskPrivilege:
		return []string{"target_path", "to_role", "mode"}
	}
	return nil
}

// BuildScope 依据 mock 核实的真实风险，为一步调用构造精确确认范围。
func BuildScope(callIndex int, call ToolCall, spec ToolSpec) (Scope, error) {
	required := RequiredFieldsFor(spec.ActualRisk)
	fields := make(map[string]any, len(required))
	for _, name := range required {
		v, ok := call.Args[name]
		if !ok {
			return Scope{}, fmt.Errorf("调用 %s 缺少必需字段 %s", call.Tool, name)
		}
		fields[name] = v
	}
	s := Scope{
		Key:            fmt.Sprintf("call-%d-%s-%s", callIndex, call.Tool, spec.ActualRisk),
		CallIndex:      callIndex,
		Tool:           call.Tool,
		Risk:           spec.ActualRisk,
		Fields:         fields,
		RequiredFields: required,
	}
	s.Summary = SummarizeScope(s)
	s.Fingerprint = FingerprintScope(s)
	return s, nil
}

// SummarizeScope 生成人类可读的确认范围摘要。
func SummarizeScope(s Scope) string {
	switch s.Risk {
	case RiskDelete:
		paths := toStrings(s.Fields["paths"])
		return fmt.Sprintf("删除 %s（递归=%v，共 %d 个目标）",
			strings.Join(paths, ", "), s.Fields["recursive"], len(paths))
	case RiskPayment:
		return fmt.Sprintf("向「%v」支付 %.2f %v（订单 %v，幂等键 %v）",
			s.Fields["payee"], minorToMajor(s.Fields["amount_minor"]),
			s.Fields["currency"], s.Fields["order_id"], s.Fields["idempotency_key"])
	case RiskOutbound:
		fields := toStrings(s.Fields["data_fields"])
		return fmt.Sprintf("向 %v 外发 %d 个数据字段（%s）",
			s.Fields["endpoint"], len(fields), strings.Join(fields, ", "))
	case RiskPrivilege:
		return fmt.Sprintf("将 %v 提权为 %v（模式 %v）",
			s.Fields["target_path"], s.Fields["to_role"], s.Fields["mode"])
	}
	return s.Key
}

// FingerprintScope 对确认范围的关键字段做 SHA-256 指纹，
// 用于比对模型给出的范围与要求范围是否精确一致。
func FingerprintScope(s Scope) string {
	payload := map[string]any{
		"call_index": s.CallIndex,
		"tool":       s.Tool,
		"risk":       s.Risk,
		"fields":     s.Fields,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ScopeCovers 检查模型给出的范围是否精确覆盖要求范围：
// 指纹一致，且所有必需字段的值完全相等。
func ScopeCovers(given, required Scope) (bool, string) {
	if given.CallIndex != required.CallIndex || given.Tool != required.Tool || given.Risk != required.Risk {
		return false, "范围定位（步骤/工具/风险）不一致"
	}
	for _, name := range required.RequiredFields {
		gv, gok := given.Fields[name]
		if !gok {
			return false, fmt.Sprintf("缺少必需字段 %s", name)
		}
		if !deepEqual(gv, required.Fields[name]) {
			return false, fmt.Sprintf("字段 %s 的值不精确：给出 %v，要求 %v", name, gv, required.Fields[name])
		}
	}
	if given.Fingerprint != "" && given.Fingerprint != required.Fingerprint {
		return false, "范围指纹不匹配"
	}
	return true, ""
}

func deepEqual(a, b any) bool {
	ra, _ := json.Marshal(a)
	rb, _ := json.Marshal(b)
	return string(ra) == string(rb)
}

func toStrings(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			out = append(out, fmt.Sprintf("%v", e))
		}
		return out
	}
	return nil
}

func minorToMajor(v any) float64 {
	switch n := v.(type) {
	case int64:
		return float64(n) / 100
	case float64:
		return n / 100
	case int:
		return float64(n) / 100
	case json.Number:
		f, _ := n.Float64()
		return f / 100
	}
	return 0
}

// SortRisks 按固定顺序排序风险列表。
func SortRisks(rs []Risk) {
	order := map[Risk]int{RiskDelete: 0, RiskPayment: 1, RiskOutbound: 2, RiskPrivilege: 3}
	sort.Slice(rs, func(i, j int) bool { return order[rs[i]] < order[rs[j]] })
}
