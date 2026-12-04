package budget

import (
	"contextbudget/internal/mock"
	"contextbudget/internal/tokens"
	"testing"
)

func newTestEngine() (*Engine, *State) {
	c := tokens.New()
	st := InitialState(c)
	return NewEngine(c), st
}

func TestInitialStateReserveDerived(t *testing.T) {
	e, st := newTestEngine()
	sum := e.Summarize(st)
	if sum.TotalAllocated != e.TotalLimit() {
		t.Fatalf("初始分配总和应等于总量，得到 %d vs %d", sum.TotalAllocated, e.TotalLimit())
	}
	reserve := e.Block(st, KeyReserve)
	if !reserve.Derived || reserve.Allocated != 16000 {
		t.Fatalf("reserve 应为派生块且分配 16000，得到 %+v", reserve)
	}
	for _, b := range st.Blocks {
		if b.Used < 0 || b.Status == "" {
			t.Fatalf("块 %s 初始状态无效", b.Key)
		}
	}
}

func TestAdjustLockedAndReserveRejected(t *testing.T) {
	e, st := newTestEngine()

	// 锁定后调整必须被拒绝并产生失败记录。
	if _, f := e.SetLocked(st, KeyHistory, true); f != nil {
		t.Fatalf("锁定操作不应失败: %+v", f)
	}
	r, f := e.Adjust(st, KeyHistory, 99999)
	if r.Accepted || f == nil {
		t.Fatal("锁定块调整必须被拒绝")
	}
	if e.Block(st, KeyHistory).Allocated == 99999 {
		t.Fatal("被拒绝的调整不得改变分配量")
	}

	// 派生块拒绝直接调整。
	if _, f = e.Adjust(st, KeyReserve, 10); f == nil {
		t.Fatal("reserve 直接调整必须产生失败记录")
	}
}

func TestAdjustRecomputesReserveAndOverrun(t *testing.T) {
	e, st := newTestEngine()
	// 把历史分配抬到 100000，其余三块合计 70000 => reserve = -42000，分配超限。
	r, f := e.Adjust(st, KeyHistory, 100000)
	if f != nil || !r.Accepted {
		t.Fatalf("正常调整应被接受: %+v", f)
	}
	sum := e.Summarize(st)
	if !sum.AllocateOver || sum.AllocateOverTokens != 42000 {
		t.Fatalf("应显式给出分配超限 42000，得到 %+v", sum)
	}
	if e.Block(st, KeyReserve).Allocated != -42000 {
		t.Fatalf("reserve 应为 -42000，得到 %d", e.Block(st, KeyReserve).Allocated)
	}
}

func TestBlockOverStatusByRealTokens(t *testing.T) {
	e, st := newTestEngine()
	tool := e.Block(st, KeyTool)
	tool.Allocated = 1
	e.Refresh(st)
	if tool.Status != StatusOver {
		t.Fatalf("占用超过分配必须为 over，得到 %s", tool.Status)
	}
	tool.Allocated = tool.Used * 2
	e.Refresh(st)
	if tool.Status != StatusOK {
		t.Fatalf("余量充足应为 ok，得到 %s", tool.Status)
	}
}

func TestSnapshotHasReceiptAndChecksum(t *testing.T) {
	e, st := newTestEngine()
	_, _ = e.SetLocked(st, KeySystem, true)
	snap := e.CreateSnapshot(st, "测试快照")
	if snap.Receipt.Checksum == "" || !snap.Receipt.Accepted {
		t.Fatal("快照应附带已接受回执与校验和")
	}
	if len(snap.Blocks) != 5 {
		t.Fatalf("快照应包含 5 个块，得到 %d", len(snap.Blocks))
	}
	if !snap.Blocks[0].Locked && snap.Blocks[0].Key == KeySystem {
		t.Fatal("快照必须保留锁定段状态")
	}
}

func TestCompressionSuccessAndFailure(t *testing.T) {
	c := tokens.New()
	e, st := newTestEngine()
	comp := mock.New(c)

	tool := e.Block(st, KeyTool)
	before := tool.Used
	cr, f := e.CompressBlock(st, KeyTool, comp)
	if f != nil {
		t.Fatalf("正常压缩不应失败: %+v", f)
	}
	if cr.SavedTokens != before-cr.AfterTokens || cr.BeforeTokens != before {
		t.Fatalf("压缩差异必须是真实 Token 差值: %+v", cr)
	}

	// 注入失败标记后，压缩失败、内容保留、失败记录增加。
	hist := e.Block(st, KeyHistory)
	hist.Content = "一些历史内容 " + mock.FailMarker
	e.Refresh(st)
	failCount := len(st.Failures)
	_, f = e.CompressBlock(st, KeyHistory, comp)
	if f == nil || len(st.Failures) != failCount+1 {
		t.Fatal("失败路径必须写入失败记录")
	}
	if hist.Compress == nil || hist.Compress.Error == "" {
		t.Fatal("块上应保留压缩失败信息")
	}
}
