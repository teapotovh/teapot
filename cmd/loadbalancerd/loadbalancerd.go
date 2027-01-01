package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/kubelog"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/loadbalancer"
)

const (
	CodeConfig                = -1
	CodeLog                   = -2
	CodeObservability         = -3
	CodeInitControllerRuntime = -4
	CodeInitLoadBalancer      = -5
	CodeRun                   = -6
)

type Config struct {
	Log               log.LogConfig
	Observability     observability.ObservabilityConfig
	ControllerRuntime controllerruntime.ManagerConfig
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

	logger = observability.WithHandler(logger)

	kubelog.WithLogger(logger.With("sub", "klog"))

	run := run.NewRun(run.RunConfig{Timeout: time.Minute}, logger.With("sub", "run"))

	observability, err := observability.NewObservability(cfg.Observability, logger.With("sub", "observability"))
	if err != nil {
		logger.Error("error while initiating the observability subsystem", "err", err)
		os.Exit(CodeObservability)
	}

	controllerruntime, err := controllerruntime.NewManager(
		cfg.ControllerRuntime,
		logger.With("sub", "controllerruntime"),
	)
	if err != nil {
		logger.Error("error while initializing controller runtime manager", "err", err)
		os.Exit(CodeInitControllerRuntime)
	}

	lb := loadbalancer.NewLoadBalancer(logger.With("sub", "loadbalancer"))

	observability.RegisterMetrics(controllerruntime)
	observability.RegisterReadyz(controllerruntime)
	observability.RegisterLivez(controllerruntime)
	observability.RegisterTracing(controllerruntime)

	if err := controllerruntime.Register(lb); err != nil {
		logger.Error("error while initializing loadbalancer controller", "err", err)
		os.Exit(CodeInitLoadBalancer)
	}

	run.Add("observability", observability, nil)
	run.Add("controllerruntime", controllerruntime, nil)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running loadbalancer components", "err", err)
		os.Exit(CodeRun)
	}
}
