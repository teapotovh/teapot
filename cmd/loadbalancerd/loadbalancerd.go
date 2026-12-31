package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/kubelog"
	"github.com/teapotovh/teapot/lib/log"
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
	fs := fs.OS{}

	cfg, err := config.Load[Config, Spec](fs)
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

	lb, err := loadbalancer.NewLoadBalancer(cfg.LoadBalancer, logger.With("sub", "loadbalancer"))
	if err != nil {
		logger.Error("error while initializing loadbalancer controller", "err", err)
		os.Exit(CodeInitLoadBalancer)
	}

	mgr := lb.Manager()
	if err := lb.Register(mgr); err != nil {
		logger.Error("error while initializing loadbalancer controller", "err", err)
		os.Exit(CodeInitLoadBalancer)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := mgr.Start(ctx); err != nil {
		logger.Error("error while running loadbalancer controller", "err", err)
		os.Exit(CodeRun)
	}
}
