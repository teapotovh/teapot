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
	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/kubelog"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/ccm"
	"github.com/teapotovh/teapot/service/ccm/externalip"
	"github.com/teapotovh/teapot/service/ccm/initialize"
	"github.com/teapotovh/teapot/service/ccm/internalip"
)

const (
	CodeConfig         = -1
	CodeLog            = -2
	CodeInitCCM        = -3
	CodeInitExternalIP = -4
	CodeInitInternalIP = -5
	CodeInitInitialize = -6
	CodeRun            = -7
)

type Config struct {
	Components []string
	Log        log.LogConfig
	CCM        ccm.CCMConfig
	ExternalIP externalip.ExternalIPConfig
	InternalIP internalip.InternalIPConfig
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

	ccm, err := ccm.NewCCM(cfg.CCM, logger.With("sub", "ccm"))
	if err != nil {
		logger.Error("error while initializing ccm controller", "err", err)
		os.Exit(CodeInitCCM)
	}

	run.Add("ccm", ccm, nil)

	if slices.Contains(cfg.Components, "externalip") {
		externalip, err := externalip.NewExternalIP(ccm, cfg.ExternalIP, logger.With("sub", "externalip"))
		if err != nil {
			logger.Error("error while initializing externalip component", "err", err)
			os.Exit(CodeInitExternalIP)
		}

		run.Add("externalip", externalip, nil)
	}

	if slices.Contains(cfg.Components, "internalip") {
		internalip, err := internalip.NewInternalIP(ccm, cfg.InternalIP, logger.With("sub", "internalip"))
		if err != nil {
			logger.Error("error while initializing internalip component", "err", err)
			os.Exit(CodeInitInternalIP)
		}

		run.Add("internalip", internalip, nil)
	}

	if slices.Contains(cfg.Components, "initilize") {
		initialize, err := initialize.NewInitialize(ccm, logger.With("sub", "initialize"))
		if err != nil {
			logger.Error("error while initializing initialize component", "err", err)
			os.Exit(CodeInitInitialize)
		}

		run.Add("initialize", initialize, nil)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running ccm components", "err", err)
		os.Exit(CodeRun)
	}
}
