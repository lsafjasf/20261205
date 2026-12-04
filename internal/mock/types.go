// Package mock 提供仅使用 Go 标准库实现的本地模拟控制面，
// 返回 API Key 与模型权限等样例数据，并支持停用 / 撤销 / 停止操作。
package mock

import "time"

// APIKey 是 API Key 样例；KeyHint 仅保留掩码提示，绝不返回完整密钥。
type APIKey struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	Name       string     `json:"name"`
	Status     string     `json:"status"` // active | disabled
	KeyHint    string     `json:"key_hint"`
	CreatedAt  time.Time  `json:"created_at"`
	DisabledAt *time.Time `json:"disabled_at,omitempty"`
}

// ModelPermission 是租户对模型的授权样例。
type ModelPermission struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	Model      string     `json:"model"`
	Permission string     `json:"permission"` // invoke
	Status     string     `json:"status"`     // granted | revoked
	GrantedAt  time.Time  `json:"granted_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// TaskQueue 是租户任务队列样例。
type TaskQueue struct {
	ID        string     `json:"id"`
	TenantID  string     `json:"tenant_id"`
	Name      string     `json:"name"`
	Status    string     `json:"status"` // running | stopped
	Workers   int        `json:"workers"`
	StoppedAt *time.Time `json:"stopped_at,omitempty"`
}

// FaultControl 是 mock 的故障注入控制请求。
type FaultControl struct {
	Action    string `json:"action"`     // disable_api_key|revoke_model_permission|stop_queue
	FailTimes int    `json:"fail_times"` // 前 N 次调用返回 500；0 清除规则
}

// DemoTenantID 是本地 mock 播种样例所属的演示租户 ID。
const DemoTenantID = "t-1001"

func seedTime(day int, hour, minute int) time.Time {
	return time.Date(2026, time.November, day, hour, minute, 0, 0, time.UTC)
}

// SeedData 返回确定性的本地样例数据。
func SeedData() ([]APIKey, []ModelPermission, []TaskQueue) {
	disabledAt := seedTime(18, 9, 30)
	keys := []APIKey{
		{ID: "ak-t1001-01", TenantID: DemoTenantID, Name: "生产推理密钥", Status: "active", KeyHint: "sk-demo-****a1b2", CreatedAt: seedTime(10, 9, 0)},
		{ID: "ak-t1001-02", TenantID: DemoTenantID, Name: "批处理任务密钥", Status: "active", KeyHint: "sk-demo-****77cd", CreatedAt: seedTime(11, 14, 20)},
		{ID: "ak-t1001-03", TenantID: DemoTenantID, Name: "测试联调密钥", Status: "active", KeyHint: "sk-demo-****e09f", CreatedAt: seedTime(15, 11, 5)},
		{ID: "ak-t1001-04", TenantID: DemoTenantID, Name: "旧版接入密钥", Status: "disabled", KeyHint: "sk-demo-****2b88", CreatedAt: seedTime(2, 8, 45), DisabledAt: &disabledAt},
	}
	perms := []ModelPermission{
		{ID: "mp-t1001-01", TenantID: DemoTenantID, Model: "demo-model-4o", Permission: "invoke", Status: "granted", GrantedAt: seedTime(10, 9, 5)},
		{ID: "mp-t1001-02", TenantID: DemoTenantID, Model: "demo-model-pro", Permission: "invoke", Status: "granted", GrantedAt: seedTime(10, 9, 6)},
		{ID: "mp-t1001-03", TenantID: DemoTenantID, Model: "demo-embedding-v2", Permission: "invoke", Status: "granted", GrantedAt: seedTime(12, 16, 0)},
		{ID: "mp-t1001-04", TenantID: DemoTenantID, Model: "demo-vision-lite", Permission: "invoke", Status: "granted", GrantedAt: seedTime(16, 10, 30)},
	}
	queues := []TaskQueue{
		{ID: "q-t1001-ingest", TenantID: DemoTenantID, Name: "数据接入队列", Status: "running", Workers: 4},
		{ID: "q-t1001-inference", TenantID: DemoTenantID, Name: "推理任务队列", Status: "running", Workers: 8},
		{ID: "q-t1001-export", TenantID: DemoTenantID, Name: "导出任务队列", Status: "running", Workers: 2},
	}
	return keys, perms, queues
}
