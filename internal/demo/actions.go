package demo

import (
	"errors"
	"fmt"
	"strings"

	"audit-export/internal/audit"
	"audit-export/internal/delete"
	"audit-export/internal/policy"
	"audit-export/internal/store"
)

// runDeletionScenarios exercises the field-allowlist deletion rule:
// one mixed request is rejected wholesale, then two allowed requests
// scrub fields across a chain and across a subject's chains.
func runDeletionScenarios(svc *delete.Service, st *store.Store, summary *Summary) ([]audit.DeletionRecord, error) {
	actor := policy.Principal{ID: "demo-admin", Role: "admin", AuthMethod: "demo"}
	records := make([]audit.DeletionRecord, 0, 3)

	rejectedReq := audit.DeletionRequest{
		RequestID: "demo-del-reject-001",
		Target:    audit.DeletionTarget{Type: "chain", ID: "chain-req-1002"},
		Fields:    []string{"payload.prompt", "payload.api_key", "event_id"},
		Reason:    "演示：请求包含非白名单/完整性字段，必须整单拒绝且不改动数据",
	}
	rec, err := svc.Delete(rejectedReq, actor)
	if err == nil {
		return records, fmt.Errorf("expected rejection for fields %v", rejectedReq.Fields)
	}
	var rejected *delete.FieldsRejectedError
	if !errors.As(err, &rejected) {
		return records, fmt.Errorf("unexpected deletion error: %w", err)
	}
	records = append(records, rec)

	mutated, ok := st.Get("evt-model-1002-1")
	if !ok {
		return records, fmt.Errorf("missing evt-model-1002-1")
	}
	if mutated.Payload["api_key"] == nil || mutated.Payload["prompt"] == nil {
		return records, fmt.Errorf("rejected request mutated chain-req-1002 payload")
	}

	appliedChain, err := svc.Delete(audit.DeletionRequest{
		RequestID: "demo-del-apply-001",
		Target:    audit.DeletionTarget{Type: "chain", ID: "chain-req-1004"},
		Fields:    []string{"payload.prompt", "actor.email"},
		Reason:    "演示：用户删除请求，仅移除白名单字段",
	}, actor)
	if err != nil {
		return records, fmt.Errorf("applied chain deletion failed: %w", err)
	}
	records = append(records, appliedChain)
	if appliedChain.EventsAffected != 4 {
		return records, fmt.Errorf("chain deletion affected=%d want 4", appliedChain.EventsAffected)
	}
	for _, ev := range st.Filter("chain-req-1004", "", 0) {
		if ev.Actor.Email != "" {
			return records, fmt.Errorf("chain-req-1004 actor email still present on %s", ev.EventID)
		}
	}
	if modelEv, exists := st.Get("evt-model-1004-1"); exists {
		if _, stillThere := modelEv.Payload["prompt"]; stillThere {
			return records, fmt.Errorf("chain-req-1004 prompt still present")
		}
	}

	appliedSubject, err := svc.Delete(audit.DeletionRequest{
		RequestID: "demo-del-apply-002",
		Target:    audit.DeletionTarget{Type: "subject", ID: "u-1001"},
		Fields:    []string{"actor.phone"},
		Reason:    "演示：按主体移除联系电话，覆盖其全部调用链",
	}, actor)
	if err != nil {
		return records, fmt.Errorf("applied subject deletion failed: %w", err)
	}
	records = append(records, appliedSubject)
	if appliedSubject.EventsAffected != 13 {
		return records, fmt.Errorf("subject deletion affected=%d want 13", appliedSubject.EventsAffected)
	}
	for _, ev := range st.List() {
		if ev.Actor.UserID == "u-1001" && ev.Actor.Phone != "" {
			return records, fmt.Errorf("u-1001 phone still present on %s", ev.EventID)
		}
	}

	summary.Notes = append(summary.Notes, fmt.Sprintf(
		"删除场景：拒绝 1 单（非白名单字段 %s，数据零改动）；应用 2 单（chain-req-1004 影响 %d 事件，u-1001 电话跨链影响 %d 事件）",
		strings.Join(rejected.Rejected, ","), appliedChain.EventsAffected, appliedSubject.EventsAffected))
	return records, nil
}
