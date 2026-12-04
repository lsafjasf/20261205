package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"tenantdeactivate/internal/state"
)

// run 是 CLI 分发入口，返回进程退出码；便于测试直接调用。
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}
	switch args[0] {
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	case "mock":
		return cmdMock(args[1:], stdout, stderr)
	case "init":
		return cmdInit(args[1:], stdout, stderr)
	case "run", "deactivate", "resume":
		return cmdRun(args[1:], stdout, stderr)
	case "status":
		return cmdStatus(args[1:], stdout, stderr)
	case "audit":
		return cmdAudit(args[1:], stdout, stderr)
	case "purge":
		return cmdPurge(args[1:], stdout, stderr)
	case "reset":
		return cmdReset(args[1:], stdout, stderr)
	case "demo":
		return cmdDemo(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "未知子命令: %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `tenant-deactivate — 租户停用流程（Go 1.24 标准库）

用法:
  tenant-deactivate demo [flags]                 一键端到端演示（内置本地 mock + 故障恢复）
  tenant-deactivate mock [--addr 127.0.0.1:18080]
                                                启动本地 mock 控制面（API Key/模型权限/队列样例）
  tenant-deactivate init --tenant t-1001        初始化租户记录与本地样例数据
  tenant-deactivate run --tenant t-1001         执行/恢复停用流程（断点续跑，幂等）
  tenant-deactivate status --tenant t-1001      输出终端状态页
  tenant-deactivate audit --tenant t-1001       查看最小必要审计流水
  tenant-deactivate purge --tenant t-1001        执行已到期的数据清除计划（--force 立即执行）
  tenant-deactivate reset --tenant t-1001 --confirm
                                                清理某租户的全部 JSON 状态与产物

通用 flag:
  --data-dir string   JSON 状态根目录（默认 $TDA_DATA_DIR 或 ./state）
  --tenant string     租户 ID（默认 $TDA_TENANT 或 t-1001）
  --mock string       本地 mock 地址（默认 $TDA_MOCK_URL 或 http://127.0.0.1:18080）

故障注入（可重复，用于验证失败阻断与分段恢复）:
  --fault export:2:1        导出分段 #2 第 1 次尝试失败
  --fault delete:1:2        删除分段 #1 前 2 次尝试失败
  --fault revoke_model_permissions:1
                            阶段级故障：撤销模型权限第 1 次尝试失败
  也可在 <data-dir>/faults.json 中配置 {"faults":[{"target":"export","segment":2,"fail_times":1}]}

完整文档见 README.md。
`)
}

func defaultDataDir() string {
	if v := os.Getenv("TDA_DATA_DIR"); v != "" {
		return v
	}
	return "state"
}

func defaultTenant() string {
	if v := os.Getenv("TDA_TENANT"); v != "" {
		return v
	}
	return "t-1001"
}

func defaultMockURL() string {
	if v := os.Getenv("TDA_MOCK_URL"); v != "" {
		return v
	}
	return "http://127.0.0.1:18080"
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

// faultList 实现 flag.Value，收集多个 --fault 规格。
type faultList []state.FaultEntry

func (f *faultList) String() string { return fmt.Sprintf("%v", *f) }
func (f *faultList) Set(spec string) error {
	entry, err := parseFaultSpec(spec)
	if err != nil {
		return err
	}
	*f = append(*f, entry)
	return nil
}

// parseFaultSpec 解析故障规格，语法见 usage。
func parseFaultSpec(spec string) (state.FaultEntry, error) {
	parts := strings.Split(strings.TrimSpace(spec), ":")
	entry := state.FaultEntry{Segment: -1, FailTimes: 1}
	switch len(parts) {
	case 1:
		entry.Target = parts[0]
	case 2:
		entry.Target = parts[0]
		n, err := strconv.Atoi(parts[1])
		if err != nil {
			return entry, fmt.Errorf("故障规格 %q 的次数/分段不是整数: %w", spec, err)
		}
		if entry.Target == "export" || entry.Target == "delete" {
			entry.Segment = n
		} else {
			entry.FailTimes = n
		}
	case 3:
		entry.Target = parts[0]
		seg, err := strconv.Atoi(parts[1])
		if err != nil {
			return entry, fmt.Errorf("故障规格 %q 的分段不是整数: %w", spec, err)
		}
		times, err := strconv.Atoi(parts[2])
		if err != nil {
			return entry, fmt.Errorf("故障规格 %q 的失败次数不是整数: %w", spec, err)
		}
		entry.Segment, entry.FailTimes = seg, times
	default:
		return entry, fmt.Errorf("故障规格 %q 格式错误，应为 target[:segment][:failTimes]", spec)
	}
	if entry.Target == "" {
		return entry, errors.New("故障目标不能为空")
	}
	if entry.FailTimes <= 0 {
		entry.FailTimes = 1
	}
	return entry, nil
}
