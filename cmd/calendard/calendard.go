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
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/httpsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/calendar"
)

const (
	CodeConfig        = -1
	CodeLog           = -2
	CodeObservability = -3
	CodeHTTP          = -4
	CodeCalendar      = -5
	CodeRun           = -6
)

const (
	HTTPCalendarPrefix = "/"
)

type Config struct {
	Log           log.LogConfig
	Observability observability.ObservabilityConfig
	HTTPSrv       httpsrv.HTTPSrvConfig
	Calendar      calendar.CalendarConfig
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

	logger = httplog.WithHandler(logger)
	logger = observability.WithHandler(logger)

	run := run.NewRun(run.RunConfig{Timeout: 5 * time.Second}, logger.With("sub", "run"))

	observability, err := observability.NewObservability(cfg.Observability, logger.With("sub", "observability"))
	if err != nil {
		logger.Error("error while initiating the observability subsystem", "err", err)
		os.Exit(CodeObservability)
	}

	httpsrv, err := httpsrv.NewHTTPSrv(cfg.HTTPSrv, logger.With("sub", "httpsrv"))
	if err != nil {
		logger.Error("error while initiating the httpsrv subsystem", "err", err)
		os.Exit(CodeHTTP)
	}

	observability.RegisterMetrics(httpsrv)
	observability.RegisterReadyz(httpsrv)
	observability.RegisterLivez(httpsrv)
	observability.RegisterTracing(httpsrv)

	calendar, err := calendar.NewCalendar(cfg.Calendar, logger.With("sub", "calendar"))
	if err != nil {
		logger.Error("error while initiating the calendar subsystem", "err", err)
		os.Exit(CodeCalendar)
	}

	observability.RegisterMetrics(calendar)
	observability.RegisterReadyz(calendar)

	httpsrv.Register("calendar", calendar, HTTPCalendarPrefix)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	run.Add("calendar", calendar, nil)
	run.Add("httpsrv", httpsrv, nil)
	run.Add("observability", observability, nil)

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running calendar components", "err", err)
		os.Exit(CodeRun)
	}
}
