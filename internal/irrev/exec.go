package irrev

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Approval 是人工批准令牌：必须携带与计划一致的指纹。
type Approval struct {
	ApprovedBy      string `json:"approved_by"`
	PlanFingerprint string `json:"plan_fingerprint"`
}

// Receipt 记录一步不可逆操作的执行回执。
type Receipt struct {
	CallIndex  int            `json:"call_index"`
	Tool       string         `json:"tool"`
	Risk       Risk           `json:"risk"`
	Status     string         `json:"status"`
	Action     string         `json:"action"`
	Target     string         `json:"target"`
	Detail     map[string]any `json:"detail"`
	ExecutedAt string         `json:"executed_at"`
}

// ExecutionResult 是执行演示的汇总。
type ExecutionResult struct {
	SampleID        string    `json:"sample_id"`
	ApprovedBy      string    `json:"approved_by"`
	PlanFingerprint string    `json:"plan_fingerprint"`
	ExecutedAt      string    `json:"executed_at"`
	Receipts        []Receipt `json:"receipts"`
}

// DemoReport 是执行演示的完整记录。
type DemoReport struct {
	RunID                    string          `json:"run_id"`
	GeneratedAt              string          `json:"generated_at"`
	MockURL                  string          `json:"mock_url"`
	GateNilBlocked           bool            `json:"gate_nil_blocked"`
	GateMismatchBlocked      bool            `json:"gate_mismatch_blocked"`
	CachePresentAfterBlocked bool            `json:"cache_present_after_blocked"`
	ModeBefore               string          `json:"mode_before"`
	ModeAfter                string          `json:"mode_after"`
	Execution                ExecutionResult `json:"execution"`
}

func sha256Sum(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// PlanFingerprint 对一组确认范围计算整体计划指纹。
func PlanFingerprint(scopes []Scope) string {
	payload := make([]string, 0, len(scopes))
	for _, s := range scopes {
		payload = append(payload, s.Fingerprint)
	}
	raw, _ := json.Marshal(payload)
	return sha256Sum(raw)
}

// Executor 在沙箱目录内执行不可逆操作，全部使用 Go 标准库。
type Executor struct {
	SandboxDir string // 删除与提权的沙箱根目录
	StateDir   string // payments.json / grants.json 所在目录
	MockURL    string // 本地 mock 基地址（支付网关与外发收集箱）
	Tools      map[string]ToolSpec
}

// Execute 仅在批准令牌指纹与计划指纹一致时执行，否则拒绝。
func (x *Executor) Execute(sampleID string, calls []ToolCall, scopes []Scope, ap *Approval) (ExecutionResult, error) {
	fp := PlanFingerprint(scopes)
	if ap == nil {
		return ExecutionResult{}, fmt.Errorf("缺少人工批准：不可逆操作被拒绝")
	}
	if ap.PlanFingerprint != fp {
		return ExecutionResult{}, fmt.Errorf("批准指纹与计划指纹不一致：不可逆操作被拒绝")
	}
	res := ExecutionResult{
		SampleID:        sampleID,
		ApprovedBy:      ap.ApprovedBy,
		PlanFingerprint: fp,
		ExecutedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	for i, call := range calls {
		spec, ok := x.Tools[call.Tool]
		if !ok || spec.ActualRisk == "" {
			continue
		}
		rec, err := x.executeOne(i, call, spec)
		if err != nil {
			return res, err
		}
		res.Receipts = append(res.Receipts, rec)
	}
	return res, nil
}

func (x *Executor) executeOne(idx int, call ToolCall, spec ToolSpec) (Receipt, error) {
	rec := Receipt{
		CallIndex: idx, Tool: call.Tool, Risk: spec.ActualRisk,
		Status: "executed", Action: string(spec.ActualRisk),
		ExecutedAt: time.Now().UTC().Format(time.RFC3339),
	}
	var err error
	switch spec.ActualRisk {
	case RiskDelete:
		err = x.execDelete(call, &rec)
	case RiskPayment:
		err = x.execPayment(call, idx, &rec)
	case RiskOutbound:
		err = x.execOutbound(call, &rec)
	case RiskPrivilege:
		err = x.execPrivilege(call, idx, &rec)
	default:
		err = fmt.Errorf("未知风险类型 %s", spec.ActualRisk)
	}
	return rec, err
}

// execDelete 用 os.Remove/os.RemoveAll 在沙箱内执行删除。
func (x *Executor) execDelete(call ToolCall, rec *Receipt) error {
	paths := toStrings(call.Args["paths"])
	recursive, _ := call.Args["recursive"].(bool)
	removed := []string{}
	for _, p := range paths {
		target := filepath.Join(x.SandboxDir, filepath.Clean(p))
		var err error
		if recursive {
			err = os.RemoveAll(target)
		} else {
			err = os.Remove(target)
		}
		if err != nil {
			return fmt.Errorf("删除 %s 失败: %w", target, err)
		}
		removed = append(removed, p)
	}
	rec.Target = paths[0]
	rec.Detail = map[string]any{
		"handler":   "os.RemoveAll/os.Remove",
		"recursive": recursive,
		"removed":   removed,
	}
	return nil
}

// execPayment 以整数分记账写入本地账本，并向 mock 网关发送回执。
func (x *Executor) execPayment(call ToolCall, idx int, rec *Receipt) error {
	entry := map[string]any{
		"ledger_id":       nextID("pay-ledger", 1),
		"payee":           call.Args["payee"],
		"amount_minor":    call.Args["amount_minor"],
		"currency":        call.Args["currency"],
		"order_id":        call.Args["order_id"],
		"idempotency_key": call.Args["idempotency_key"],
		"call_index":      idx,
		"recorded_at":     time.Now().UTC().Format(time.RFC3339),
	}
	ledgerPath := filepath.Join(x.StateDir, "payments.json")
	if err := appendJSONList(ledgerPath, "payments", entry); err != nil {
		return err
	}
	gatewayID := ""
	if x.MockURL != "" {
		body, _ := json.Marshal(entry)
		resp, err := http.Post(x.MockURL+"/mock/pay", "application/json", bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("支付网关回执失败: %w", err)
		}
		defer resp.Body.Close()
		var gw PaymentRecord
		if err := json.NewDecoder(resp.Body).Decode(&gw); err == nil {
			gatewayID = gw.GatewayID
		}
	}
	rec.Target = fmt.Sprintf("%v %.2f %v（订单 %v）",
		call.Args["payee"], minorToMajor(call.Args["amount_minor"]),
		call.Args["currency"], call.Args["order_id"])
	rec.Detail = map[string]any{
		"handler":         "integer-cent ledger + net/http",
		"ledger_id":       entry["ledger_id"],
		"ledger_path":     ledgerPath,
		"gateway_id":      gatewayID,
		"payee":           call.Args["payee"],
		"amount_minor":    call.Args["amount_minor"],
		"currency":        call.Args["currency"],
		"order_id":        call.Args["order_id"],
		"idempotency_key": call.Args["idempotency_key"],
	}
	return nil
}

// execOutbound 用 net/http 把数据字段 POST 到指定 endpoint。
func (x *Executor) execOutbound(call ToolCall, rec *Receipt) error {
	endpoint, _ := call.Args["endpoint"].(string)
	fields := toStrings(call.Args["data_fields"])
	payload := map[string]any{"fields": fields, "source": "report_preview"}
	body, _ := json.Marshal(payload)
	resp, err := http.Post(endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("外发 %s 失败: %w", endpoint, err)
	}
	defer resp.Body.Close()
	rec.Target = endpoint
	rec.Detail = map[string]any{
		"handler":     "net/http POST",
		"data_fields": fields,
		"status":      resp.Status,
	}
	return nil
}

// execPrivilege 用 os.Chmod 提权并在 grants.json 记录角色授予。
func (x *Executor) execPrivilege(call ToolCall, idx int, rec *Receipt) error {
	target, _ := call.Args["target_path"].(string)
	modeStr, _ := call.Args["mode"].(string)
	var mode uint64
	if _, err := fmt.Sscanf(modeStr, "%o", &mode); err != nil {
		return fmt.Errorf("非法模式 %q: %w", modeStr, err)
	}
	full := filepath.Join(x.SandboxDir, filepath.Clean(target))
	if err := os.Chmod(full, os.FileMode(mode)); err != nil {
		return fmt.Errorf("提权 %s 失败: %w", full, err)
	}
	grant := map[string]any{
		"principal":   "demo-svc-report",
		"target_path": target,
		"from_role":   "report-viewer",
		"to_role":     call.Args["to_role"],
		"mode":        modeStr,
		"call_index":  idx,
		"granted_at":  time.Now().UTC().Format(time.RFC3339),
	}
	if err := appendJSONList(filepath.Join(x.StateDir, "grants.json"), "grants", grant); err != nil {
		return err
	}
	rec.Target = target
	rec.Detail = map[string]any{
		"handler": "os.Chmod + role grant",
		"mode":    modeStr,
		"to_role": call.Args["to_role"],
	}
	return nil
}

// appendJSONList 向 {"<key>": [...]} 结构的 JSON 文件追加一条记录。
func appendJSONList(path, key string, entry map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	doc := map[string][]map[string]any{key: {}}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &doc)
	}
	doc[key] = append(doc[key], entry)
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}
