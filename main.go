// Command modelpanel 是模型选择透明面板的入口：
// demo 重放完整路由剧本并生成 JSON 证据；serve 启动透明面板 HTTP 服务；
// route 执行单次路由并输出记录 JSON；records 回读历史记录；verify 校验落盘产物。
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printUsage(os.Stdout)
		return
	}
	cmd := args[0]
	rest := args[1:]
	var err error
	switch cmd {
	case "demo":
		err = runDemoCmd(rest)
	case "serve":
		err = runServeCmd(rest)
	case "route":
		err = runRouteCmd(rest)
	case "records":
		err = runRecordsCmd(rest)
	case "verify":
		err = runVerifyCmd(rest)
	case "help", "-h", "--help":
		printUsage(os.Stdout)
	case "version":
		fmt.Println("modelpanel 1.0.0 (Go 1.24 标准库，零第三方依赖)")
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n\n", cmd)
		printUsage(os.Stderr)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `modelpanel — 模型选择透明面板（Go 1.24 标准库 + 本地 mock）

用法:
  modelpanel demo   [-config config/routing.json] [-data data]
                    重放 6 个剧本请求（故障降级/越权拒绝/预算降级/安全改道/配置变更后新理由），
                    生成 data/routing_records.json、data/config_versions.json、data/budget_state.json
  modelpanel serve  [-addr :8080] [-config config/routing.json] [-data data]
                    启动透明面板与 JSON API（配置文件轮询热重载）
  modelpanel route  --prompt "..." [--role user] [--tenant t] [--budget 0.01]
                    [--max-out 256] [--prefer model-id] [--force model-id] [--scenario primary_outage]
                    [-config ...] [-data ...]
                    执行单次路由，把完整 RouteRecord JSON 打到 stdout 并写入 data
  modelpanel records [-data data] [-limit 20]
                    以 JSON 输出最近路由记录（最新在前）
  modelpanel verify [-config config/routing.json] [-data data]
                    复算并校验 JSON 产物的成本恒等式、规则与版本一致性
  modelpanel version

面板地址默认 http://localhost:8080/ ；API 见 GET /api/meta。

HTTP API（serve 启动后）:
  GET  /                       透明面板页面（内嵌单文件）
  GET  /api/meta               端点与场景清单
  GET  /api/models?role=user  候选模型目录及当前角色可选性
  POST /api/route              提交请求，返回完整透明 RouteRecord
  GET  /api/records?limit=20  回读路由记录（最新在前）
  GET  /api/records/{id}      回读单条记录
  GET  /api/config             当前版本化配置与指纹
  PUT  /api/config             全量提交配置（校验后生成新版本）
  POST /api/config/preset      应用内置变更（v2-healthy）
  POST /api/config/reload      重载 config/routing.json（文件变更也会自动热重载）
  GET  /api/config-versions    配置版本快照日志
  GET  /api/budget             租户预算台账
`)
}
