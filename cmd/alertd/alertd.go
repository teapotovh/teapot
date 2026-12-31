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
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/httpsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/alert"
	"github.com/teapotovh/teapot/service/alert/alertmanager"
)

const (
	CodeConfig        = -1
	CodeLog           = -2
	CodeObservability = -3
	CodeAlert         = -4
	CodeHTTP          = -5
	CodeAlertManager  = -6
	CodeRun           = -7
)

const (
	HTTPAlertManagerPrefix = "/alertmanager"
)

type Config struct {
	Components    []string
	Log           log.LogConfig
	Observability observability.ObservabilityConfig
	HTTPSrv       httpsrv.HTTPSrvConfig
	Alert         alert.AlertConfig
	AlertManager  alertmanager.AlertManagerConfig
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

	logger = httplog.WithHandler(logger)
	logger = observability.WithHandler(logger)

	run := run.NewRun(run.RunConfig{Timeout: 5 * time.Second}, logger.With("sub", "run"))

	observability, err := observability.NewObservability(cfg.Observability, logger.With("sub", "observability"))
	if err != nil {
		logger.Error("error while initiating the observability subsystem", "err", err)
		os.Exit(CodeObservability)
	}

	alert, err := alert.NewAlert(cfg.Alert, logger.With("sub", "alert"))
	if err != nil {
		logger.Error("error while initiating the alert subsystem", "err", err)
		os.Exit(CodeAlert)
	}

	observability.RegisterMetrics(alert)
	observability.RegisterReadyz(alert)
	observability.RegisterTracing(alert)

	httpsrv, err := httpsrv.NewHTTPSrv(cfg.HTTPSrv, logger.With("sub", "httpsrv"))
	if err != nil {
		logger.Error("error while initiating the httpsrv subsystem", "err", err)
		os.Exit(CodeHTTP)
	}

	observability.RegisterMetrics(httpsrv)
	observability.RegisterReadyz(httpsrv)
	observability.RegisterLivez(httpsrv)
	observability.RegisterTracing(httpsrv)

	if slices.Contains(cfg.Components, "alertmanager") {
		alertmanager, err := alertmanager.NewAlertManager(
			alert,
			cfg.AlertManager,
			logger.With("sub", "alertmanager"),
		)
		if err != nil {
			logger.Error("error while initiating the httpsrv subsystem", "err", err)
			os.Exit(CodeAlertManager)
		}

		httpsrv.Register("alertmanager", alertmanager, HTTPAlertManagerPrefix)
		observability.RegisterMetrics(alertmanager)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	run.Add("httpsrv", httpsrv, nil)
	run.Add("observability", observability, nil)
	run.Add("alert", alert, nil)

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running alert components", "err", err)
		os.Exit(CodeRun)
	}
}
