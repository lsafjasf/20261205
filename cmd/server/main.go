package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"multimodal-upload/internal/config"
	"multimodal-upload/internal/queue"
	"multimodal-upload/internal/rbac"
	"multimodal-upload/internal/server"
	"multimodal-upload/internal/store"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := config.Default()

	files, err := store.NewFileStore(cfg.DataDir)
	if err != nil {
		log.Error("初始化文件存储失败", "err", err)
		os.Exit(1)
	}
	defer files.Close()

	state, err := store.NewStateStore(cfg.DataDir)
	if err != nil {
		log.Error("初始化状态存储失败", "err", err)
		os.Exit(1)
	}

	policy := rbac.NewPolicy()
	manager := queue.NewManager(cfg, files, state, log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	manager.Start(ctx)

	handler := server.New(cfg, policy, files, state, manager, log)
	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Info("多模态上传服务启动", "addr", cfg.Addr, "dataDir", cfg.DataDir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("HTTP 服务异常", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	log.Info("收到退出信号，开始优雅关闭")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("优雅关闭失败", "err", err)
	}
}
