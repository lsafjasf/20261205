// Command tenant-deactivate 是租户停用流程的命令行入口。
// 所有能力仅使用 Go 1.24 标准库；状态与检查点均以 JSON 文件落盘。
package main

import (
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
