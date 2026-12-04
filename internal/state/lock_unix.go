//go:build linux || darwin

package state

import (
	"fmt"
	"os"
	"syscall"
)

// TenantLock 持有租户级排他文件锁。
type TenantLock struct {
	file *os.File
}

// LockTenant 对 locks/<tenant>.lock 加排他锁；同一租户的并发停用会失败。
func (s *Store) LockTenant(tenantID string) (*TenantLock, error) {
	if err := os.MkdirAll(s.LockDir(), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.LockPath(tenantID), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("打开锁文件: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("租户 %s 已有停用任务在运行（文件锁）: %w", tenantID, err)
	}
	return &TenantLock{file: f}, nil
}

// Unlock 释放锁并关闭文件。
func (l *TenantLock) Unlock() error {
	if l == nil || l.file == nil {
		return nil
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	return l.file.Close()
}
