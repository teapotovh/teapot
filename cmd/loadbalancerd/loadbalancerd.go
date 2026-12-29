package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/kubelog"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/loadbalancer"
)

const (
	CodeConfig           = -1
	CodeLog              = -2
	CodeInitLoadBalancer = -3
	CodeRun              = -4
)

type Config struct {
	Log          log.LogConfig
	LoadBalancer loadbalancer.LoadBalancerConfig
}

func main() {
	filesystem := fs.OS{}

	cfg, err := config.Load[Config, Spec](filesystem)
	if err != nil {
		// Use the default slog logger, as our internal one has not been setup yet.
		slog.Error("error while loading config", "err", err) //nolint:sloglint
		os.Exit(CodeConfig)
	}

	logger, err := log.NewLogger(cfg.Log)
	if err != nil {
		// Use the default slog logger, as our internal one has not been setup yet.
		slog.Error("error while configuring the logger", "err", err) //nolint:sloglint
		os.Exit(CodeLog)
	}

	kubelog.WithLogger(logger.With("sub", "klog"))

	run := run.NewRun(run.RunConfig{Timeout: 5 * time.Second}, logger.With("sub", "run"))

	lb, err := loadbalancer.NewLoadBalancer(cfg.LoadBalancer, logger.With("sub", "loadbalancer"))
	if err != nil {
		logger.Error("error while initializing loadbalancer controller", "err", err)
		os.Exit(CodeInitLoadBalancer)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	run.Add("loadbalancer", lb, nil)

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running loadbalancer components", "err", err)
		os.Exit(CodeRun)
	}
}
