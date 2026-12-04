package budget

import "sync"

// fileLocker 隔离文件读写的并发访问。
type fileLocker struct{ mu sync.Mutex }

func (l *fileLocker) Lock()   { l.mu.Lock() }
func (l *fileLocker) Unlock() { l.mu.Unlock() }
