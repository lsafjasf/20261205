// Package budget 实现上下文预算的分配规则、状态计算、快照与失败记录。
package budget

// 五个预算块的固定标识，前端按接口返回的顺序重新排布。
const (
	KeySystem    = "system"
	KeyHistory   = "history"
	KeyRetrieval = "retrieval"
	KeyTool      = "tool"
	KeyReserve   = "reserve"
)

// 块状态：ok 正常 / warning 接近上限 / over 已超限。
const (
	StatusOK      = "ok"
	StatusWarning = "warning"
	StatusOver    = "over"
)

// Block 描述单个预算块的完整状态。
type Block struct {
	Key        string       `json:"key"`
	Label      string       `json:"label"`
	Allocated  int          `json:"allocated"`
	Used       int          `json:"used"`
	Locked     bool         `json:"locked"`
	Lockable   bool         `json:"lockable"`
	Derived    bool         `json:"derived"`
	Status     string       `json:"status"`
	Content    string       `json:"content"`
	Processing bool         `json:"processing"`
	Compress   *Compression `json:"compression,omitempty"`
}

// Remaining 返回保留差异范围（分配减占用），负值表示已超限。
func (b Block) Remaining() int { return b.Allocated - b.Used }

// Compression 记录本地 mock 压缩前后的真实 Token 差异。
type Compression struct {
	BeforeTokens int     `json:"beforeTokens"`
	AfterTokens  int     `json:"afterTokens"`
	SavedTokens  int     `json:"savedTokens"`
	Ratio        float64 `json:"ratio"`
	Status       string  `json:"status"`
	Error        string  `json:"error,omitempty"`
	At           string  `json:"at"`
}

// BlockSnapshot 是快照中单块的只读副本。
type BlockSnapshot struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Allocated int    `json:"allocated"`
	Used      int    `json:"used"`
	Locked    bool   `json:"locked"`
	Status    string `json:"status"`
}

// Snapshot 是锁定段与历史分配的持久化快照，附带回执。
type Snapshot struct {
	ID         string          `json:"id"`
	At         string          `json:"at"`
	Reason     string          `json:"reason"`
	TotalLimit int             `json:"totalLimit"`
	Blocks     []BlockSnapshot `json:"blocks"`
	Receipt    Receipt         `json:"receipt"`
}

// Receipt 是每次变更的持久化回执，校验和覆盖快照/变更负载。
type Receipt struct {
	ID       string `json:"id"`
	Action   string `json:"action"`
	At       string `json:"at"`
	Checksum string `json:"checksum"`
	Accepted bool   `json:"accepted"`
	Detail   string `json:"detail,omitempty"`
}

// FailureRecord 记录被拒绝的调整或 mock 压缩失败，持久化保留。
type FailureRecord struct {
	ID       string `json:"id"`
	At       string `json:"at"`
	BlockKey string `json:"blockKey"`
	Action   string `json:"action"`
	Error    string `json:"error"`
}

// State 是写入 JSON 文件的完整持久化状态。
type State struct {
	Version    int             `json:"version"`
	TotalLimit int             `json:"totalLimit"`
	Blocks     []*Block        `json:"blocks"`
	Snapshots  []Snapshot      `json:"snapshots"`
	Receipts   []Receipt       `json:"receipts"`
	Failures   []FailureRecord `json:"failures"`
	UpdatedAt  string          `json:"updatedAt"`
}

// Summary 是接口返回的总览数据，超限以真实 Token 差值显式表达。
type Summary struct {
	TotalLimit         int     `json:"totalLimit"`
	TotalUsed          int     `json:"totalUsed"`
	TotalAllocated     int     `json:"totalAllocated"`
	ReserveAllocated   int     `json:"reserveAllocated"`
	UsageOverTokens    int     `json:"usageOverTokens"`
	AllocateOverTokens int     `json:"allocateOverTokens"`
	UsageOver          bool    `json:"usageOver"`
	AllocateOver       bool    `json:"allocateOver"`
	UsedRatio          float64 `json:"usedRatio"`
}
