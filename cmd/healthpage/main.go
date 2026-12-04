// Command healthpage 启动模型端点健康页：
// 本地 mock 故障样例 + 标准库持续探测 + JSON 曲线/路由维护 + 恢复后逐步放量。
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"healthpage/internal/app"
)

func envString(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
		log.Printf("环境变量 %s=%q 无法解析为 duration，使用默认 %s", key, v, fallback)
	}
	return fallback
}

func main() {
	cfg := app.DefaultConfig()

	flag.StringVar(&cfg.WebAddr, "addr", envString("HEALTHPAGE_ADDR", cfg.WebAddr), "健康页 HTTP 监听地址")
	flag.StringVar(&cfg.MockAddr, "mock-addr", envString("HEALTHPAGE_MOCK_ADDR", cfg.MockAddr), "本地 mock HTTP 监听地址")
	flag.StringVar(&cfg.DataDir, "data-dir", envString("HEALTHPAGE_DATA_DIR", cfg.DataDir), "JSON 状态文件目录")
	tick := flag.Duration("tick", envDuration("HEALTHPAGE_TICK", cfg.Tick), "探测评估间隔（如 1s、200ms）")
	probeTimeout := flag.Duration("probe-timeout", cfg.ProbeTimeout, "单次探测超时")
	window := flag.Duration("window", cfg.Window, "成功率等指标的默认滑动窗口")
	fast := flag.Bool("fast", false, "压缩剧本与放量时间（约 10 秒走完 故障→恢复→100% 放量）")
	flag.Parse()

	cfg.Tick = *tick
	cfg.ProbeTimeout = *probeTimeout
	cfg.Window = *window
	cfg.Fast = *fast

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	application, err := app.New(cfg)
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}

	log.Printf("模型端点健康页已启动: %s/", application.WebBase())
	log.Printf("本地 mock 端点: %s/v1/chat/completions", application.MockBase())
	log.Printf("曲线文件: %s/recovery_curve.json", cfg.DataDir)
	log.Printf("路由文件: %s/routing.json", cfg.DataDir)
	if cfg.Fast {
		log.Printf("已启用 --fast：评估间隔 %s，压缩故障剧本与放量驻留", cfg.Tick)
	}

	if err := application.Run(ctx); err != nil {
		log.Fatalf("运行失败: %v", err)
	}
	log.Println("收到退出信号，服务已关闭")
}
