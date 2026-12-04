package budget

import (
	"contextbudget/internal/tokens"
	"time"
)

// DefaultTotalLimit 是上下文预算总量（Token）。
const DefaultTotalLimit = 128000

// warningRatio 达到分配量 80% 进入 warning；超过 100% 为 over。
const warningRatio = 0.8

// Engine 承载分词器与预算规则，所有数值均以真实 Token 计。
type Engine struct {
	counter    tokens.Counter
	totalLimit int
	now        func() time.Time
}

// NewEngine 创建引擎并注入 Token 计数器。
func NewEngine(c tokens.Counter) *Engine {
	return &Engine{counter: c, totalLimit: DefaultTotalLimit, now: time.Now}
}

// Counter 暴露分词器，供接口返回计算明细。
func (e *Engine) Counter() tokens.Counter { return e.counter }

// TotalLimit 返回预算总量。
func (e *Engine) TotalLimit() int { return e.totalLimit }

// Block 按键查找预算块。
func (e *Engine) Block(st *State, key string) *Block {
	for _, b := range st.Blocks {
		if b.Key == key {
			return b
		}
	}
	return nil
}

// Refresh 依据各块内容重算 Used，并联动重算 reserve 与全部状态。
func (e *Engine) Refresh(st *State) {
	for _, b := range st.Blocks {
		if b.Derived {
			continue
		}
		b.Used = e.counter.Count(b.Content)
	}
	e.recomputeReserve(st)
	for _, b := range st.Blocks {
		b.Status = blockStatus(b)
	}
	st.UpdatedAt = e.now().UTC().Format(time.RFC3339Nano)
}

// recomputeReserve 按规则计算保留空间：总量减去其余四块的分配量。
// 该值允许为负，负数即为分配层面的真实超限 Token 数，不做比例掩盖。
func (e *Engine) recomputeReserve(st *State) {
	allocatedElsewhere := 0
	for _, b := range st.Blocks {
		if !b.Derived {
			allocatedElsewhere += b.Allocated
		}
	}
	reserve := e.Block(st, KeyReserve)
	reserve.Allocated = e.totalLimit - allocatedElsewhere
}

func blockStatus(b *Block) string {
	if b.Allocated <= 0 || b.Used > b.Allocated {
		return StatusOver
	}
	if float64(b.Used) >= float64(b.Allocated)*warningRatio {
		return StatusWarning
	}
	return StatusOK
}

// Summarize 计算总览，超限差值以真实 Token 数返回。
func (e *Engine) Summarize(st *State) Summary {
	s := Summary{TotalLimit: e.totalLimit}
	for _, b := range st.Blocks {
		s.TotalUsed += b.Used
		s.TotalAllocated += b.Allocated
		if b.Key == KeyReserve {
			s.ReserveAllocated = b.Allocated
		}
	}
	if s.TotalUsed > e.totalLimit {
		s.UsageOver = true
		s.UsageOverTokens = s.TotalUsed - e.totalLimit
	}
	// reserve = 总量 - 其余四块分配，为负即说明四块分配超出总量，
	// 超限量以真实 Token 差值显式给出，而不是靠百分比缩放展示。
	if s.ReserveAllocated < 0 {
		s.AllocateOver = true
		s.AllocateOverTokens = -s.ReserveAllocated
	}
	s.UsedRatio = float64(s.TotalUsed) / float64(e.totalLimit)
	return s
}

// Adjust 调整非派生、非锁定块的分配量；锁定块与保留块拒绝调整并记录失败。
func (e *Engine) Adjust(st *State, key string, allocated int) (*Receipt, *FailureRecord) {
	b := e.Block(st, key)
	if b == nil {
		return e.reject(st, key, "adjust", "预算块不存在")
	}
	if b.Derived {
		return e.reject(st, key, "adjust", "保留空间由其余四块分配量自动推导，不能直接调整")
	}
	if b.Locked {
		return e.reject(st, key, "adjust", "该预算块已锁定，调整被拒绝")
	}
	if allocated < 0 {
		return e.reject(st, key, "adjust", "分配量不能为负数")
	}
	b.Allocated = allocated
	e.Refresh(st)
	detail := ""
	if b.Status == StatusOver {
		detail = "调整已生效但该块占用超过新分配量，状态为超限"
	}
	return e.accept(st, "adjust", key, detail), nil
}

// SetContent 更新块内容并立即重算真实 Token 占用。
func (e *Engine) SetContent(st *State, key, content string) (*Receipt, *FailureRecord) {
	b := e.Block(st, key)
	if b == nil {
		return e.reject(st, key, "set_content", "预算块不存在")
	}
	if b.Derived {
		return e.reject(st, key, "set_content", "保留空间没有可编辑内容")
	}
	if b.Locked {
		return e.reject(st, key, "set_content", "该预算块已锁定，内容修改被拒绝")
	}
	b.Content = content
	e.Refresh(st)
	return e.accept(st, "set_content", key, ""), nil
}

// SetLocked 锁定或解锁块；保留空间为派生块，不允许锁定。
func (e *Engine) SetLocked(st *State, key string, locked bool) (*Receipt, *FailureRecord) {
	b := e.Block(st, key)
	if b == nil {
		return e.reject(st, key, "set_locked", "预算块不存在")
	}
	if b.Derived {
		return e.reject(st, key, "set_locked", "保留空间是派生块，不参与锁定")
	}
	b.Locked = locked
	e.Refresh(st)
	action := "lock"
	if !locked {
		action = "unlock"
	}
	return e.accept(st, action, key, ""), nil
}

func (e *Engine) accept(st *State, action, key, detail string) *Receipt {
	r := Receipt{
		ID:       newID(),
		Action:   action,
		At:       e.now().UTC().Format(time.RFC3339Nano),
		Accepted: true,
		Detail:   detail,
	}
	r.Checksum = checksum(r.ID + r.Action + r.At + key)
	st.Receipts = append(st.Receipts, r)
	return &r
}

func (e *Engine) reject(st *State, key, action, msg string) (*Receipt, *FailureRecord) {
	at := e.now().UTC().Format(time.RFC3339Nano)
	f := FailureRecord{ID: newID(), At: at, BlockKey: key, Action: action, Error: msg}
	st.Failures = append(st.Failures, f)
	r := Receipt{
		ID:       newID(),
		Action:   action,
		At:       at,
		Accepted: false,
		Detail:   msg,
	}
	r.Checksum = checksum(r.ID + r.Action + r.At + key + msg)
	st.Receipts = append(st.Receipts, r)
	st.UpdatedAt = at
	return &r, &f
}
