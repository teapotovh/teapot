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
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/files/garbagecollector"
)

const (
	CodeConfig           = -1
	CodeLog              = -2
	CodeObservability    = -3
	CodeGarbageCollector = -4
	CodeRun              = -5
)

type Config struct {
	Log              log.LogConfig
	Observability    observability.ObservabilityConfig
	GarbageCollector garbagecollector.Config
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

	observability, err := observability.NewObservability(
		cfg.Observability,
		logger.With("sub", "observability"),
	)
	if err != nil {
		logger.Error("error while initiating the observability subsystem", "err", err)
		os.Exit(CodeObservability)
	}

	collector, err := garbagecollector.NewGarbageCollector(
		context.Background(),
		cfg.GarbageCollector,
		logger.With("sub", "garbagecollector"),
	)
	if err != nil {
		logger.Error("error while initiating the garbage collector", "err", err)
		os.Exit(CodeGarbageCollector)
	}

	observability.RegisterMetrics(collector)
	observability.RegisterReadyz(collector)

	run := run.NewRun(run.RunConfig{Timeout: 5 * time.Second}, logger.With("sub", "run"))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	run.Add("observability", observability, nil)
	run.Add("garbagecollector", collector, nil)

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running the garbage collector", "err", err)
		os.Exit(CodeRun)
	}
}
