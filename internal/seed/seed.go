// Package seed 初始化租户记录与本地样例数据。
package seed

import (
	"fmt"
	"os"
	"time"

	"tenantdeactivate/internal/state"
)

// Record 是本地租户数据记录（导出 / 删除的最小单位）。
type Record struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	Seq       int       `json:"seq"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
	Content   string    `json:"content"`
}

// Bootstrap 创建（或复用）租户记录并生成 count 条确定性数据记录。
// segmentSize 仅用于记录与提示；分段计划由 segjob 按相同大小切分。
func Bootstrap(store *state.Store, tenantID, name string, count, segmentSize int) (*state.TenantRecord, error) {
	if count <= 0 {
		count = 23
	}
	if segmentSize <= 0 {
		segmentSize = 5
	}
	now := time.Now().UTC()

	rec := &state.TenantRecord{
		TenantID:  tenantID,
		Name:      name,
		Status:    state.TenantActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	var old state.TenantRecord
	if err := state.LoadJSON(store.TenantPath(tenantID), &old); err == nil {
		rec = &old
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	for i := 1; i <= count; i++ {
		id := RecordID(i)
		r := Record{
			ID:        id,
			TenantID:  tenantID,
			Seq:       i,
			Type:      "demo_record",
			CreatedAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Minute),
			Content:   fmt.Sprintf("租户 %s 的第 %d 条示例数据，用于验证分段导出与分段删除。", tenantID, i),
		}
		path := recordPath(store, tenantID, id)
		if err := state.SaveJSON(path, r); err != nil {
			return nil, fmt.Errorf("写入样例记录 %s: %w", id, err)
		}
	}
	if err := state.SaveJSON(store.TenantPath(tenantID), rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// RecordID 生成第 i 条记录的稳定 ID。
func RecordID(seq int) string {
	return fmt.Sprintf("rec-%06d", seq)
}

func recordPath(store *state.Store, tenantID, id string) string {
	return fmt.Sprintf("%s/%s.json", store.RecordDir(tenantID), id)
}
