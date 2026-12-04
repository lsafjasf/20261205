package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"tenantdeactivate/internal/mock"
)

func cmdMock(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("mock", stderr)
	addr := fs.String("addr", "127.0.0.1:18080", "mock 监听地址")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	server := mock.NewServer()
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintf(stderr, "监听 %s 失败: %v（端口是否被占用？）\n", *addr, err)
		return 1
	}
	httpServer := &http.Server{Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() { errCh <- httpServer.Serve(listener) }()

	fmt.Fprintf(stdout, "本地 mock 控制面已启动: http://%s\n", listener.Addr().String())
	fmt.Fprintln(stdout, "样例端点:")
	fmt.Fprintln(stdout, "  GET  /v1/tenants/t-1001/api-keys")
	fmt.Fprintln(stdout, "  POST /v1/api-keys/{id}/disable")
	fmt.Fprintln(stdout, "  GET  /v1/tenants/t-1001/model-permissions")
	fmt.Fprintln(stdout, "  POST /v1/model-permissions/{id}/revoke")
	fmt.Fprintln(stdout, "  GET  /v1/tenants/t-1001/queues")
	fmt.Fprintln(stdout, "  POST /v1/queues/{id}/stop")
	fmt.Fprintln(stdout, "  GET  /mock/state          查看 mock 内存状态")
	fmt.Fprintln(stdout, "  POST /mock/control/fault   注入瞬时故障")
	fmt.Fprintln(stdout, "按 Ctrl+C 停止。")

	select {
	case <-ctx.Done():
		fmt.Fprintln(stdout, "\n收到退出信号，正在关闭 mock ...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			fmt.Fprintf(stderr, "关闭 mock 出错: %v\n", err)
			return 1
		}
		return 0
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(stderr, "mock 服务异常: %v\n", err)
			return 1
		}
		return 0
	}
}
