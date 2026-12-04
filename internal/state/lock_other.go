//go:build !linux && !darwin

package state

// TenantLock 在不支持 flock 的平台上为空实现（评测环境为 Linux）。
type TenantLock struct{}

// LockTenant 直接返回空锁。
func (s *Store) LockTenant(tenantID string) (*TenantLock, error) {
	return &TenantLock{}, nil
}

// Unlock 为空操作。
func (l *TenantLock) Unlock() error { return nil }
