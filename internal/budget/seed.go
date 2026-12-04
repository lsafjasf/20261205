package budget

import "contextbudget/internal/tokens"

// BlockOrder 是五个预算块的规范顺序，前端依据接口数据重新排布。
var BlockOrder = []string{KeySystem, KeyHistory, KeyRetrieval, KeyTool, KeyReserve}

var blockLabels = map[string]string{
	KeySystem:    "系统指令",
	KeyHistory:   "历史",
	KeyRetrieval: "检索",
	KeyTool:      "工具结果",
	KeyReserve:   "保留空间",
}

// 初始分配量之和等于 DefaultTotalLimit，reserve 由引擎推导保持一致。
var initialAllocation = map[string]int{
	KeySystem:    16000,
	KeyHistory:   42000,
	KeyRetrieval: 24000,
	KeyTool:      30000,
}

var initialContent = map[string]string{
	KeySystem: `系统指令：你是上下文预算可视化助手。
1. 始终按真实 Token 展示占用，禁止用显示比例掩盖超限。
2. 锁定块不可调整；保留空间由其余四块分配量自动推导。
3. 每次变更都要生成回执，锁定段与分配快照持久化到 JSON 文件。
4. 压缩前后差异由本地 mock 给出，失败必须记录失败原因。`,
	KeyHistory: `历史消息示例：
用户：请把上下文预算拆成系统指令、历史、检索、工具结果和保留空间。
助手：已按五类拆分，分配规则由 Go 1.24 标准库分词计算。
用户：页面通过接口读取后重新排布，用户调整后每块状态即时刷新。`,
	KeyRetrieval: `检索片段：
[doc-1] Go 1.24 标准库 net/http 提供 ServeMux 方法路由，适合构建无第三方依赖的接口。
[doc-2] encoding/json 支持 MarshalIndent，可将状态持久化为可读 JSON。
[doc-3] crypto/sha256 可用于回执校验和，保证快照可校验。`,
	KeyTool: `工具结果示例：
$ go test ./internal/tokens/
ok  contextbudget/internal/tokens  0.002s
返回 JSON：{"blocks": 5, "persisted": true, "file": "data/state.json"}
说明：工具结果块同样按分词器统计真实 Token，超长时标记超限。`,
}

// InitialState 构造首次启动的种子状态，并完成一次真实 Token 重算。
func InitialState(c tokens.Counter) *State {
	st := &State{Version: 1, TotalLimit: DefaultTotalLimit}
	for _, key := range BlockOrder {
		b := &Block{
			Key:      key,
			Label:    blockLabels[key],
			Lockable: key != KeyReserve,
		}
		if alloc, ok := initialAllocation[key]; ok {
			b.Allocated = alloc
		}
		if content, ok := initialContent[key]; ok {
			b.Content = content
		}
		if key == KeyReserve {
			b.Derived = true
			b.Label = blockLabels[KeyReserve]
		}
		st.Blocks = append(st.Blocks, b)
	}
	NewEngine(c).Refresh(st)
	return st
}
