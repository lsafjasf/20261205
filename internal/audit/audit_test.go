package audit

import (
	"path/filepath"
	"testing"
)

func TestDeleteNotRestoredAndIDsUnique(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.json")
	log, err := Open(path)
	if err != nil {
		t.Fatalf("打开审计日志失败: %v", err)
	}

	first, err := log.Append(ActionSimulated, "actor", "p1", nil)
	if err != nil {
		t.Fatalf("追加记录失败: %v", err)
	}
	if _, err := log.Append(ActionApproved, "actor", "p1", nil); err != nil {
		t.Fatalf("追加记录失败: %v", err)
	}

	if err := log.Delete(first.ID, "actor"); err != nil {
		t.Fatalf("删除记录失败: %v", err)
	}

	deleted := log.DeletedIDs()
	if !deleted[first.ID] {
		t.Fatalf("已删除记录 %s 应出现在删除集合中", first.ID)
	}

	// 重新打开日志，删除标记必须持久化。
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("重新打开审计日志失败: %v", err)
	}
	if !reopened.DeletedIDs()[first.ID] {
		t.Fatal("重新打开后删除标记丢失，回退可能错误恢复记录")
	}

	for _, entry := range reopened.Entries() {
		if entry.ID == first.ID {
			t.Fatal("被硬删除的记录不应再出现在日志中")
		}
	}

	// 删除后新增记录的 ID 不得与历史 ID（含已删除）冲突。
	next, err := reopened.Append(ActionRolledBack, "actor", "p0", nil)
	if err != nil {
		t.Fatalf("回退记录追加失败: %v", err)
	}
	if next.ID == first.ID {
		t.Fatalf("新记录复用了已删除 ID %s", first.ID)
	}
}
