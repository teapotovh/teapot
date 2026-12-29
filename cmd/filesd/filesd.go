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
	"github.com/teapotovh/teapot/lib/grpcsrv"
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/httpsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/sshsrv"
	"github.com/teapotovh/teapot/service/files"
	filesgrpc "github.com/teapotovh/teapot/service/files/grpc"
	"github.com/teapotovh/teapot/service/files/sftp"
	"github.com/teapotovh/teapot/service/files/web"
	"github.com/teapotovh/teapot/service/files/webdav"
)

const (
	CodeConfig        = -1
	CodeLog           = -2
	CodeObservability = -3
	CodeFiles         = -4
	CodeHTTP          = -5
	CodeGRPC          = -6
	CodeWebDav        = -7
	CodeWeb           = -8
	CodeRun           = -9
	CodeSFTP          = -10
)

const (
	HTTPWebDavPrefix = files.WebDavPrefix
	HTTPWebPrefix    = "/"
)

type Config struct {
	Components    []string
	Log           log.LogConfig
	Observability observability.ObservabilityConfig
	HTTPSrv       httpsrv.HTTPSrvConfig
	GRPCSrv       grpcsrv.GRPCSrvConfig
	SSHSrv        sshsrv.SSHSrvConfig
	Files         files.FilesConfig
	Web           web.WebConfig
}

//nolint:gocyclo // The component setup is a linear list.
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

	files, err := files.NewFiles(context.Background(), cfg.Files, logger.With("sub", "files"))
	if err != nil {
		logger.Error("error while initiating the files subsystem", "err", err)
		os.Exit(CodeFiles)
	}

	observability.RegisterMetrics(files)
	observability.RegisterReadyz(files)
	observability.RegisterLivez(files)

	observability.RegisterMetrics(httpsrv)
	observability.RegisterReadyz(httpsrv)
	observability.RegisterLivez(httpsrv)

	grpcsrv, err := grpcsrv.NewGRPCSrv(cfg.GRPCSrv, logger.With("sub", "grpcsrv"))
	if err != nil {
		logger.Error("error while initiating the grpcsrv subsystem", "err", err)
		os.Exit(CodeGRPC)
	}

	observability.RegisterMetrics(grpcsrv)
	observability.RegisterReadyz(grpcsrv)
	observability.RegisterLivez(grpcsrv)
	observability.RegisterTracing(grpcsrv)

	if slices.Contains(cfg.Components, "grpc") {
		grpcsrv.Register("files", filesgrpc.NewServer(files))
	}

	if slices.Contains(cfg.Components, "webdav") {
		// The web and webdav components share the HTTP log configuration.
		webdav, err := webdav.NewWebDav(
			files,
			webdav.WebDavConfig{HTTPLog: cfg.Web.HTTPLog},
			logger.With("sub", "webdav"),
		)
		if err != nil {
			logger.Error("error while initiating the webdav subsystem", "err", err)
			os.Exit(CodeWebDav)
		}

		httpsrv.Register("webdav", webdav, HTTPWebDavPrefix)
		observability.RegisterMetrics(webdav)
	}

	var sshServer *sshsrv.SSHSrv

	if slices.Contains(cfg.Components, "sftp") {
		sftpService := sftp.NewSFTP(files, logger.With("sub", "sftp"))

		sshServer, err = sshsrv.NewSSHSrv(cfg.SSHSrv, sftpService, logger.With("sub", "sshsrv"))
		if err != nil {
			logger.Error("error while initiating the sftp subsystem", "err", err)
			os.Exit(CodeSFTP)
		}

		sshServer.Register(sshsrv.SubsystemSFTP, sftpService)

		observability.RegisterMetrics(sftpService)
		observability.RegisterMetrics(sshServer)
		observability.RegisterReadyz(sshServer)
		observability.RegisterLivez(sshServer)
	}

	if slices.Contains(cfg.Components, "web") {
		web, err := web.NewWeb(files, cfg.Web, logger.With("sub", "web"))
		if err != nil {
			logger.Error("error while initiating the web subsystem", "err", err)
			os.Exit(CodeWeb)
		}

		httpsrv.Register("web", web, HTTPWebPrefix)

		observability.RegisterMetrics(web)
	}

	run.Add("files", files, nil)
	run.Add("httpsrv", httpsrv, nil)
	run.Add("grpcsrv", grpcsrv, nil)
	run.Add("observability", observability, nil)

	if sshServer != nil {
		run.Add("sshsrv", sshServer, nil)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running files components", "err", err)
		os.Exit(CodeRun)
	}
}
