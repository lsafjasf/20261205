package status

import (
	"os"

	"tenantdeactivate/internal/state"
)

// LoadBundle 从 JSON 状态文件组装状态页所需的全部数据；
// 可选文件缺失时对应字段为 nil，不返回错误。
func LoadBundle(store *state.Store, tenantID string) Bundle {
	b := Bundle{AuditCount: store.AuditCount(tenantID)}

	var tenant state.TenantRecord
	if err := state.LoadJSON(store.TenantPath(tenantID), &tenant); err == nil {
		b.Tenant = &tenant
	}

	var exportJob state.SegmentJob
	if err := state.LoadJSON(store.JobPath(tenantID, "export"), &exportJob); err == nil {
		b.ExportJob = &exportJob
	}

	var deleteJob state.SegmentJob
	if err := state.LoadJSON(store.JobPath(tenantID, "delete"), &deleteJob); err == nil {
		b.DeleteJob = &deleteJob
	}

	if purge, err := loadPurge(store, tenantID); err == nil {
		b.Purge = purge
	}

	b.Artifacts = store.TenantArtifactPaths(tenantID)
	return b
}

func loadPurge(store *state.Store, tenantID string) (*state.PurgeSchedule, error) {
	var purge state.PurgeSchedule
	if err := state.LoadJSON(store.PurgePath(tenantID), &purge); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return &purge, nil
}
