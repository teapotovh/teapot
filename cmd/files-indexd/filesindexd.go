package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	flag "github.com/spf13/pflag"

	liblog "github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/files/indexer"
)

const (
	CodeLog           = -1
	CodeObservability = -2
	CodeIndexer       = -3
	CodeRun           = -4
)

func main() {
	fs, getLogConfig := liblog.LogFlagSet()
	flag.CommandLine.AddFlagSet(fs)

	fs, getObservabilityConfig := observability.ObservabilityFlagSet("files-indexer")
	flag.CommandLine.AddFlagSet(fs)

	fs, getIndexerConfig := indexer.IndexerFlagSet()
	flag.CommandLine.AddFlagSet(fs)

	flag.Parse()

	logger, err := liblog.NewLogger(getLogConfig())
	if err != nil {
		// This is the only place where we use the default slog logger,
		// as our internal one has not been setup yet.
		slog.Error("error while configuring the logger", "err", err) //nolint:sloglint
		os.Exit(CodeLog)
	}

	observability, err := observability.NewObservability(
		getObservabilityConfig(),
		logger.With("sub", "observability"),
	)
	if err != nil {
		logger.Error("error while initiating the observability subsystem", "err", err)
		os.Exit(CodeObservability)
	}

	idx, err := indexer.NewIndexer(getIndexerConfig(), logger.With("sub", "indexer"))
	if err != nil {
		logger.Error("error while initiating the indexer", "err", err)
		os.Exit(CodeIndexer)
	}

	observability.RegisterMetrics(idx)

	run := run.NewRun(run.RunConfig{Timeout: 5 * time.Second}, logger.With("sub", "run"))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	run.Add("indexer", idx, nil)
	run.Add("observability", observability, nil)

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running the indexer", "err", err)
		os.Exit(CodeRun)
	}
}
