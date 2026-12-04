package budget

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// newID 生成回执/快照/失败记录使用的短标识。
func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// rand.Read 在主流系统上不会失败；兜底用确定性填充避免空 ID。
		return "cb00000000000000"
	}
	return "cb" + hex.EncodeToString(b)
}

// checksum 使用标准库 sha256 计算回执校验和。
func checksum(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

// SnapshotChecksum 对快照内的分配与锁定数据计算稳定校验和。
func SnapshotChecksum(blocks []BlockSnapshot, totalLimit int) string {
	canonical, err := json.Marshal(struct {
		TotalLimit int             `json:"totalLimit"`
		Blocks     []BlockSnapshot `json:"blocks"`
	}{TotalLimit: totalLimit, Blocks: blocks})
	if err != nil {
		return checksum("snapshot-error")
	}
	return checksum(string(canonical))
}
