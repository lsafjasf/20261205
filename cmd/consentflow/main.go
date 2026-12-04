package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"consentflow/internal/catalog"
	"consentflow/internal/consent"
	"consentflow/internal/service"
	"consentflow/internal/tutorial"
)

type config struct {
	dataDir string
	workDir string
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "serve":
		err = runServe(args)
	case "page":
		err = runPage(args)
	case "demo":
		err = runDemo(args)
	case "-h", "--help", "help":
		usage()
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "consentflow: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `consentflow - 首次使用授权流程演示（仅依赖 Go 1.24 标准库）

用法:
  consentflow serve  --addr :8080 --data ./data --workdir ./data/work
  consentflow page   --feature insight-briefing --format html --data ./data --out page.html
  consentflow demo   --data ./data --workdir ./data/work
`)
}

func commonFlags(fs *flag.FlagSet) *config {
	cfg := &config{}
	fs.StringVar(&cfg.dataDir, "data", "./data", "JSON 授权与教程状态目录")
	fs.StringVar(&cfg.workDir, "workdir", "./data/work", "mock 不可逆动作的工作目录")
	return cfg
}

func bootstrap(cfg *config) (*service.Service, func() error, error) {
	cat, err := catalog.Sample()
	if err != nil {
		return nil, nil, err
	}
	grants, err := consent.OpenStore(cfg.dataDir)
	if err != nil {
		return nil, nil, err
	}
	progress, err := tutorial.OpenStore(cfg.dataDir)
	if err != nil {
		grants.Close()
		return nil, nil, err
	}
	svc := service.New(cat, grants, progress, cfg.workDir)
	cleanup := func() error {
		return errors.Join(grants.Close(), progress.Close())
	}
	return svc, cleanup, nil
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8080", "HTTP 监听地址")
	cfg := commonFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, cleanup, err := bootstrap(cfg)
	if err != nil {
		return err
	}
	defer cleanup()

	server := &http.Server{
		Addr:              *addr,
		Handler:           svc.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		fmt.Printf("listening on http://%s (data=%s)\n", *addr, cfg.dataDir)
		errCh <- server.ListenAndServe()
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func runPage(args []string) error {
	fs := flag.NewFlagSet("page", flag.ContinueOnError)
	featureID := fs.String("feature", "insight-briefing", "功能 ID")
	format := fs.String("format", "html", "输出格式: html 或 markdown")
	out := fs.String("out", "", "输出文件，缺省打印到标准输出")
	cfg := commonFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, cleanup, err := bootstrap(cfg)
	if err != nil {
		return err
	}
	defer cleanup()

	explanation, err := svc.ExplainFeature(*featureID)
	if err != nil {
		return err
	}

	var content []byte
	switch *format {
	case "html":
		content, err = service.RenderHTML(explanation)
	case "markdown", "md":
		content = service.RenderMarkdown(explanation)
	default:
		return fmt.Errorf("unknown format %q", *format)
	}
	if err != nil {
		return err
	}

	if *out == "" {
		_, err = os.Stdout.Write(content)
		return err
	}
	return os.WriteFile(*out, content, 0o644)
}
