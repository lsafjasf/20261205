// Package audit 封装租户停用的最小必要审计流水（JSONL）。
package audit

import (
	"fmt"
	"time"

	"tenantdeactivate/internal/state"
)

// Logger 向 <data-dir>/audit/<tenant>.jsonl 追加审计条目。
type Logger struct {
	Store *state.Store
	Now   func() time.Time
}

// New 创建审计日志器。
func New(store *state.Store) *Logger {
	return &Logger{Store: store, Now: time.Now}
}

// Record 追加一条审计记录。Action 为动作名，Stage 为所属阶段，
// Result 取 state.Audit* 常量，Detail 只允许计数 / 错误类别等摘要。
func (l *Logger) Record(tenantID, action, stage, result, detail string) error {
	if l == nil || l.Store == nil {
		return nil
	}
	entry := state.AuditEntry{
		TS:       l.nowUTC(),
		TenantID: tenantID,
		Action:   action,
		Stage:    stage,
		Result:   result,
		Detail:   detail,
	}
	if err := l.Store.AppendAudit(entry); err != nil {
		return fmt.Errorf("写入审计记录 %s: %w", action, err)
	}
	return nil
}

// Read 读取某租户的全部审计条目。
func (l *Logger) Read(tenantID string) ([]state.AuditEntry, error) {
	return l.Store.ReadAudit(tenantID)
}

func (l *Logger) nowUTC() time.Time {
	if l.Now != nil {
		return l.Now().UTC()
	}
	return time.Now().UTC()
}
