package storage

import (
	"crypto/rand"
	"encoding/hex"
)

// RandomID 生成 12 位十六进制随机标识，仅用于本地记录 ID。
func RandomID() string {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		// rand.Read 极少失败；退化为全零 ID 仍保证调用链可继续，
		// 实际部署中该路径不可达。
		return "000000000000"
	}
	return hex.EncodeToString(raw)
}

// randomID 是包内别名，保持既有调用点简洁。
func randomID() string { return RandomID() }
