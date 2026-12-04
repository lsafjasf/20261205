package budget

import "time"

// maxSnapshots / maxReceipts / maxFailures 限制持久化列表无限增长。
const (
	maxSnapshots = 20
	maxReceipts  = 50
	maxFailures  = 50
)

// CreateSnapshot 持久化当前锁定段与全部块的分配快照，并附回执。
func (e *Engine) CreateSnapshot(st *State, reason string) Snapshot {
	snap := Snapshot{
		ID:         newID(),
		At:         e.now().UTC().Format(time.RFC3339Nano),
		Reason:     reason,
		TotalLimit: e.totalLimit,
		Blocks:     make([]BlockSnapshot, 0, len(st.Blocks)),
	}
	for _, b := range st.Blocks {
		snap.Blocks = append(snap.Blocks, BlockSnapshot{
			Key:       b.Key,
			Label:     b.Label,
			Allocated: b.Allocated,
			Used:      b.Used,
			Locked:    b.Locked,
			Status:    b.Status,
		})
	}
	receipt := Receipt{
		ID:       newID(),
		Action:   "snapshot",
		At:       snap.At,
		Accepted: true,
		Detail:   reason,
	}
	receipt.Checksum = SnapshotChecksum(snap.Blocks, snap.TotalLimit)
	snap.Receipt = receipt
	st.Snapshots = append([]Snapshot{snap}, st.Snapshots...)
	st.Receipts = append(st.Receipts, receipt)
	e.prune(st)
	st.UpdatedAt = snap.At
	return snap
}

// prune 裁剪历史列表，保证 JSON 文件体积有界。
func (e *Engine) prune(st *State) {
	if len(st.Snapshots) > maxSnapshots {
		st.Snapshots = st.Snapshots[:maxSnapshots]
	}
	if len(st.Receipts) > maxReceipts {
		st.Receipts = st.Receipts[len(st.Receipts)-maxReceipts:]
	}
	if len(st.Failures) > maxFailures {
		st.Failures = st.Failures[len(st.Failures)-maxFailures:]
	}
}
