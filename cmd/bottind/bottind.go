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
	"github.com/teapotovh/teapot/lib/ldapsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/bottin"
)

const (
	CodeConfig        = -1
	CodeLog           = -2
	CodeObservability = -3
	CodeLDAP          = -4
	CodeBottin        = -5
	CodeRun           = -6
)

type Config struct {
	Log           log.LogConfig
	Observability observability.ObservabilityConfig
	LDAPSrv       ldapsrv.LDAPSrvConfig
	Bottin        bottin.BottinConfig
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

	logger = observability.WithHandler(logger)

	run := run.NewRun(run.RunConfig{Timeout: 5 * time.Second}, logger.With("sub", "run"))

	observability, err := observability.NewObservability(cfg.Observability, logger.With("sub", "observability"))
	if err != nil {
		logger.Error("error while initiating the observability subsystem", "err", err)
		os.Exit(CodeObservability)
	}

	ldapsrv, err := ldapsrv.NewServer[bottin.State](cfg.LDAPSrv, logger.With("sub", "ldapsrv"))
	if err != nil {
		logger.Error("error while initiating the ldapsrv subsystem", "err", err)
		os.Exit(CodeLDAP)
	}

	bottin, err := bottin.NewBottin(cfg.Bottin, logger.With("sub", "bottin"))
	if err != nil {
		logger.Error("error while constructing server", "err", err)
		os.Exit(CodeBottin)
	}

	observability.RegisterMetrics(bottin)
	observability.RegisterReadyz(bottin)

	observability.RegisterMetrics(ldapsrv)
	observability.RegisterReadyz(ldapsrv)
	observability.RegisterLivez(ldapsrv)

	observability.RegisterTracing(ldapsrv)
	ldapsrv.Register(bottin)
	ldapsrv.Use(bottin.Middleware)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	run.Add("bottin", bottin, nil)
	run.Add("ldapsrv", ldapsrv, nil)
	run.Add("observability", observability, nil)

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running bottin components", "err", err)
		os.Exit(CodeRun)
	}
}
