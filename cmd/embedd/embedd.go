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
	"github.com/teapotovh/teapot/lib/grpcsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/embed"
)

const (
	CodeConfig        = -1
	CodeLog           = -2
	CodeObservability = -3
	CodeGRPC          = -4
	CodeRun           = -5
	CodeEmbed         = -6
)

type Config struct {
	Log           log.LogConfig
	Observability observability.ObservabilityConfig
	GRPCSrv       grpcsrv.GRPCSrvConfig
	Embed         embed.EmbedConfig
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

	run := run.NewRun(run.RunConfig{Timeout: 30 * time.Second}, logger.With("sub", "run"))

	observability, err := observability.NewObservability(
		cfg.Observability,
		logger.With("sub", "observability"),
	)
	if err != nil {
		logger.Error("error while initiating the observability subsystem", "err", err)
		os.Exit(CodeObservability)
	}

	grpcsrv, err := grpcsrv.NewGRPCSrv(cfg.GRPCSrv, logger.With("sub", "grpcsrv"))
	if err != nil {
		logger.Error("error while initiating the grpcsrv subsystem", "err", err)
		os.Exit(CodeGRPC)
	}

	observability.RegisterMetrics(grpcsrv)
	observability.RegisterReadyz(grpcsrv)
	observability.RegisterLivez(grpcsrv)
	observability.RegisterTracing(grpcsrv)

	embed, err := embed.NewEmbed(cfg.Embed, logger.With("sub", "embed"))
	if err != nil {
		logger.Error("error while initiating the embed subsystem", "err", err)
		os.Exit(CodeEmbed)
	}

	grpcsrv.Register("embed", embed)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	run.Add("embed", embed, nil)
	run.Add("grpcsrv", grpcsrv, nil)
	run.Add("observability", observability, nil)

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running embed components", "err", err)
		os.Exit(CodeRun)
	}
}
