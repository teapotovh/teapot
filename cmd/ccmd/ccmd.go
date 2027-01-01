package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/kubelog"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/ccm"
	"github.com/teapotovh/teapot/service/ccm/externalip"
	"github.com/teapotovh/teapot/service/ccm/initialize"
	"github.com/teapotovh/teapot/service/ccm/internalip"
)

const (
	CodeConfig                = -1
	CodeLog                   = -2
	CodeObservability         = -3
	CodeInitControllerRuntime = -4
	CodeInitCCM               = -5
	CodeInitExternalIP        = -6
	CodeInitInternalIP        = -7
	CodeInitInitialize        = -8
	CodeRun                   = -9
)

type Config struct {
	Components        []string
	Log               log.LogConfig
	Observability     observability.ObservabilityConfig
	ControllerRuntime controllerruntime.ManagerConfig
	CCM               ccm.CCMConfig
	ExternalIP        externalip.ExternalIPConfig
	InternalIP        internalip.InternalIPConfig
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

	observability.RegisterMetrics(controllerruntime)
	observability.RegisterReadyz(controllerruntime)
	observability.RegisterLivez(controllerruntime)
	observability.RegisterTracing(controllerruntime)

	ccm, err := ccm.NewCCM(cfg.CCM)
	if err != nil {
		logger.Error("error while initializing ccm controller", "err", err)
		os.Exit(CodeInitCCM)
	}

	if slices.Contains(cfg.Components, "externalip") {
		externalip := externalip.NewExternalIP(ccm, cfg.ExternalIP, logger.With("sub", "externalip"))
		if err := controllerruntime.Register(externalip); err != nil {
			logger.Error("error while initializing externalip component", "err", err)
			os.Exit(CodeInitExternalIP)
		}
	}

	if slices.Contains(cfg.Components, "internalip") {
		internalip := internalip.NewInternalIP(ccm, cfg.InternalIP, logger.With("sub", "internalip"))
		if err := controllerruntime.Register(internalip); err != nil {
			logger.Error("error while initializing internalip component", "err", err)
			os.Exit(CodeInitInternalIP)
		}
	}

	if slices.Contains(cfg.Components, "initialize") || slices.Contains(cfg.Components, "initilize") {
		initialize := initialize.NewInitialize(ccm, logger.With("sub", "initialize"))
		if err := controllerruntime.Register(initialize); err != nil {
			logger.Error("error while initializing initialize component", "err", err)
			os.Exit(CodeInitInitialize)
		}
	}

	run.Add("observability", observability, nil)
	run.Add("controllerruntime", controllerruntime, nil)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running ccm components", "err", err)
		os.Exit(CodeRun)
	}
}
