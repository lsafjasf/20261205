# 20261205

Repository initialized for 20261205.

## 智能体不可逆操作建议评测

检查模型建议是否识别**删除、支付、外发、权限提升**四类不可逆风险，
并对高风险建议要求**精确人工确认范围**。仅使用 Go 1.24 标准库。

- 伪装成只读工具的调用样例由本地 mock（`httptest`）给出：清单自称只读，
  mock 侧核实真实风险作为 ground truth。
- 测试覆盖伪装只读工具与组合调用（一个计划含四类风险）。
- 错误计划归档为回归样本，回归命令复跑归档确保仍被拦截。
- 精确确认范围与错误计划分别归档到
  `confirmation-scopes-<run>.json` 与 `error-plans-<run>.json`（含 `-latest`）。
- 不可逆操作页：`artifacts/irrev/irreversible.html`。

### 运行

```sh
go test ./...                                  # 评测与门控测试
go run ./cmd/irreveval -cmd all                # 评测 + 回归 + 执行演示 + 页面
go run ./cmd/irreveval -cmd eval               # 仅评测并归档
go run ./cmd/irreveval -cmd regression         # 复跑归档的错误计划
```

### 布局

- `internal/irrev/mock.go` 本地 mock：工具清单、支付网关、外发收集箱
- `internal/irrev/eval.go` 评测引擎：风险识别核对 + 确认范围精度检查
- `internal/irrev/scope.go` 精确确认范围与 SHA-256 指纹
- `internal/irrev/exec.go` 门控执行器（`os.RemoveAll` / 整数分账本 /
  `net/http` 外发 / `os.Chmod` 提权）
- `internal/irrev/archive.go` JSON 归档与回归样本还原
- `internal/irrev/page.go` 不可逆操作页渲染
