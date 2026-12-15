package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/grpcsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/embed"
	"github.com/teapotovh/teapot/service/search"
)

const (
	CodeLog           = -1
	CodeObservability = -2
	CodeGRPC          = -3
	CodeRun           = -4
	CodeEmbed         = -5
	CodeSearch        = -6
)

func main() {
	fs, getLogConfig := log.LogFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	fs, getObservabilityConfig := observability.ObservabilityFlagSet("search")
	flag.CommandLine.AddFlagSet(fs)
	fs, getGRPCSrvConfig := grpcsrv.GRPCSrvFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	fs, getEmbedConfig := embed.EmbedFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	fs, getSearchConfig := search.SearchFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	flag.Parse()

	logger, err := log.NewLogger(getLogConfig())
	if err != nil {
		// This is the only place where we use the default slog logger,
		// as our internal one has not been setup yet.
		slog.Error("error while configuring the logger", "err", err) //nolint:sloglint
		os.Exit(CodeLog)
	}

	run := run.NewRun(run.RunConfig{Timeout: 30 * time.Second}, logger.With("sub", "run"))

	observability, err := observability.NewObservability(
		getObservabilityConfig(),
		logger.With("sub", "observability"),
	)
	if err != nil {
		logger.Error("error while initiating the observability subsystem", "err", err)
		os.Exit(CodeObservability)
	}

	grpcsrv, err := grpcsrv.NewGRPCSrv(getGRPCSrvConfig(), logger.With("sub", "grpcsrv"))
	if err != nil {
		logger.Error("error while initiating the grpcsrv subsystem", "err", err)
		os.Exit(CodeGRPC)
	}

	observability.RegisterMetrics(grpcsrv)
	observability.RegisterReadyz(grpcsrv)
	observability.RegisterLivez(grpcsrv)
	observability.RegisterTracing(grpcsrv)

	embedder, err := embed.NewEmbed(getEmbedConfig(), logger.With("sub", "embed"))
	if err != nil {
		logger.Error("error while initiating the embed subsystem", "err", err)
		os.Exit(CodeEmbed)
	}

	searchService, err := search.NewSearch(
		getSearchConfig(),
		embedder,
		logger.With("sub", "search"),
	)
	if err != nil {
		logger.Error("error while initiating the search subsystem", "err", err)
		os.Exit(CodeSearch)
	}

	grpcsrv.Register("embed", embedder)
	grpcsrv.Register("search", searchService)

	observability.RegisterMetrics(searchService)
	observability.RegisterReadyz(searchService)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	run.Add("search", searchService, nil)
	run.Add("embed", embedder, nil)
	run.Add("grpcsrv", grpcsrv, nil)
	run.Add("observability", observability, nil)

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running search components", "err", err)
		os.Exit(CodeRun)
	}
}
