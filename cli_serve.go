package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"modelpanel/internal/api"
	"modelpanel/internal/service"
)

func runServeCmd(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	var c commonFlags
	addr := fs.String("addr", defaultAddr, "HTTP 监听地址")
	registerCommon(fs, &c)
	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, err := service.New(c.config, c.data)
	if err != nil {
		return err
	}
	defer svc.Stop()
	svc.StartWatcher()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.New(svc).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("透明面板监听 %s（配置 %s，数据 %s）", *addr, c.config, c.data)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-serverErr:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		log.Printf("收到退出信号，正在关闭服务…")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}
