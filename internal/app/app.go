// Package app 把 mock、探针、监控、JSON 存储、放量控制器与 Web 页面
// 装配成一个可运行的整体，供 cmd/healthpage 与端到端测试共用。
package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"healthpage/internal/curve"
	"healthpage/internal/mockup"
	"healthpage/internal/monitor"
	"healthpage/internal/probe"
	"healthpage/internal/routing"
	"healthpage/internal/web"
)

// Config 是应用配置。零值字段会被补成默认值。
type Config struct {
	WebAddr        string
	MockAddr       string
	DataDir        string
	Tick           time.Duration
	ProbeTimeout   time.Duration
	Window         time.Duration
	Fast           bool
	CurveMaxPoints int
}

// DefaultConfig 返回默认配置（端口 28080/28081，数据目录 ./data）。
func DefaultConfig() Config {
	return Config{
		WebAddr:      "127.0.0.1:28080",
		MockAddr:     "127.0.0.1:28081",
		DataDir:      "./data",
		Tick:         time.Second,
		ProbeTimeout: 5 * time.Second,
		Window:       30 * time.Second,
	}
}

// App 持有全部运行组件与监听器。
type App struct {
	cfg          Config
	webLn        net.Listener
	mockLn       net.Listener
	mock         *mockup.Server
	curveStore   *curve.Store
	routingStore *routing.Store
	controller   *routing.Controller
	monitor      *monitor.Monitor
	router       *routing.Router
	webServer    *web.Server
}

// New 完成依赖初始化与端口监听（监听在 Run 中开始服务）。
func New(cfg Config) (*App, error) {
	if cfg.WebAddr == "" {
		cfg.WebAddr = "127.0.0.1:28080"
	}
	if cfg.MockAddr == "" {
		cfg.MockAddr = "127.0.0.1:28081"
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "./data"
	}
	if cfg.Tick <= 0 {
		cfg.Tick = time.Second
	}
	if cfg.ProbeTimeout <= 0 {
		cfg.ProbeTimeout = 5 * time.Second
	}
	if cfg.Window <= 0 {
		cfg.Window = 30 * time.Second
	}
	if cfg.Fast {
		cfg.Tick = 100 * time.Millisecond
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录 %s: %w", cfg.DataDir, err)
	}

	mockLn, err := net.Listen("tcp", cfg.MockAddr)
	if err != nil {
		return nil, fmt.Errorf("监听 mock 地址 %s: %w", cfg.MockAddr, err)
	}
	webLn, err := net.Listen("tcp", cfg.WebAddr)
	if err != nil {
		_ = mockLn.Close()
		return nil, fmt.Errorf("监听健康页地址 %s: %w", cfg.WebAddr, err)
	}

	mockBase := "http://" + mockLn.Addr().String()
	timeline := mockup.DefaultTimeline()
	if cfg.Fast {
		timeline = mockup.FastTimeline()
	}
	mockSrv := mockup.New(timeline)

	curvePath := filepath.Join(cfg.DataDir, "recovery_curve.json")
	routePath := filepath.Join(cfg.DataDir, "routing.json")
	curveStore, err := curve.NewStore(curvePath, "mock-model-endpoint", cfg.CurveMaxPoints)
	if err != nil {
		_ = webLn.Close()
		_ = mockLn.Close()
		return nil, err
	}
	seed := routing.DefaultConfig(mockBase, cfg.Fast)
	routingStore, err := routing.NewStore(routePath, seed)
	if err != nil {
		_ = webLn.Close()
		_ = mockLn.Close()
		return nil, err
	}
	controller := routing.NewController(routingStore)
	router := routing.NewRouter(routingStore)

	prober := probe.New(probe.Config{
		URL:     mockBase + "/v1/chat/completions",
		Timeout: cfg.ProbeTimeout,
	})
	mon := monitor.New(monitor.Config{
		Tick:          cfg.Tick,
		DefaultWindow: cfg.Window,
		Curve:         curveStore,
		TrafficPercentFunc: func() int {
			return routingStore.Get().Ramp.TrafficPercent
		},
		PhaseFunc: func() string { return string(mockSrv.CurrentPhase()) },
		OnRecovery: func(info monitor.RecoveryInfo) {
			_, _ = controller.OnRecovery(routing.RecoveryInfo{
				RecoveredAt:     info.RecoveredAt,
				RecoverySeconds: info.RecoverySeconds,
				FailedSamples:   info.FailedSamples,
			})
		},
		OnTick: func(snap monitor.Snapshot) {
			_, _ = controller.Tick(time.Now(), snap.Status == monitor.StatusHealthy)
		},
	}, prober)

	webSrv := web.New(web.Config{
		Monitor:    mon,
		Curve:      curveStore,
		Routing:    routingStore,
		Controller: controller,
		Router:     router,
		Mock:       mockSrv,
		DataDir:    cfg.DataDir,
	})

	return &App{
		cfg:          cfg,
		webLn:        webLn,
		mockLn:       mockLn,
		mock:         mockSrv,
		curveStore:   curveStore,
		routingStore: routingStore,
		controller:   controller,
		monitor:      mon,
		router:       router,
		webServer:    webSrv,
	}, nil
}

// Run 启动全部后台循环与 HTTP 服务，阻塞到 ctx 取消后优雅关闭。
func (a *App) Run(ctx context.Context) error {
	serveErr := make(chan error, 2)
	go func() { serveErr <- a.mock.Serve(a.mockLn) }()
	go func() { serveErr <- a.webServer.HTTPServer().Serve(a.webLn) }()
	go a.monitor.Run(ctx)

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = a.webServer.Shutdown(shutdownCtx)
	_ = a.mock.Shutdown(shutdownCtx)
	// 监听器由 Server.Shutdown 关闭；兜底关闭以防重复 Serve 残留。
	_ = a.webLn.Close()
	_ = a.mockLn.Close()
	return nil
}

// WebBase 返回健康页基础 URL（端口为 0 监听时也能拿到实际端口）。
func (a *App) WebBase() string { return "http://" + a.webLn.Addr().String() }

// MockBase 返回本地 mock 基础 URL。
func (a *App) MockBase() string { return "http://" + a.mockLn.Addr().String() }

// Monitor 暴露监控器（测试与脚本使用）。
func (a *App) Monitor() *monitor.Monitor { return a.monitor }

// Curve 暴露曲线存储。
func (a *App) Curve() *curve.Store { return a.curveStore }

// Routing 暴露路由存储。
func (a *App) Routing() *routing.Store { return a.routingStore }

// Router 暴露路由代理决策环。
func (a *App) Router() *routing.Router { return a.router }

// Mock 暴露本地 mock。
func (a *App) Mock() *mockup.Server { return a.mock }

// WaitReady 轮询健康检查直到 Web 可用或超时。
func (a *App) WaitReady(ctx context.Context) error {
	client := &http.Client{Timeout: time.Second}
	url := a.WebBase() + "/api/healthz"
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return errors.New("健康页在 10s 内未就绪")
}
