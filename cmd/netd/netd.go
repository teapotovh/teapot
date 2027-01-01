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
	"github.com/teapotovh/teapot/service/net"
	"github.com/teapotovh/teapot/service/net/cni"
	"github.com/teapotovh/teapot/service/net/local"
	"github.com/teapotovh/teapot/service/net/router"
	"github.com/teapotovh/teapot/service/net/wireguard"
)

const (
	CodeConfig                = -1
	CodeLog                   = -2
	CodeObservability         = -3
	CodeInitControllerRuntime = -4
	CodeInitNet               = -5
	CodeInitWireguard         = -6
	CodeInitRouter            = -7
	CodeInitCNI               = -8
	CodeInitLoadBalancer      = -9
	CodeInitLoadBalancerARP   = -10
	CodeRun                   = -11
)

type Config struct {
	Components        []string
	Log               log.LogConfig
	Observability     observability.ObservabilityConfig
	ControllerRuntime controllerruntime.ManagerConfig
	Net               net.NetConfig
	Local             local.LocalConfig
	Wireguard         wireguard.WireguardConfig
	Router            router.RouterConfig
	CNI               cni.CNIConfig
}

//nolint:gocyclo // The component setup is a linear list.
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

	net, err := net.NewNet(cfg.Net)
	if err != nil {
		logger.Error("error while initializing net controller", "err", err)
		os.Exit(CodeInitNet)
	}

	local, err := local.NewLocal(net, fs, cfg.Local, logger.With("sub", "local"))
	if err != nil {
		logger.Error("error while initializing local component", "err", err)
		os.Exit(CodeInitNet)
	}

	if slices.Contains(cfg.Components, "local") {
		if err := controllerruntime.Register(local); err != nil {
			logger.Error("error while initializing local component", "err", err)
			os.Exit(CodeInitNet)
		}
	}

	if slices.Contains(cfg.Components, "wireguard") {
		wireguard := wireguard.NewWireguard(
			net,
			cfg.Wireguard,
			local.PrivateKey(),
			logger.With("sub", "wireguard"),
		)
		if err := controllerruntime.Register(wireguard); err != nil {
			logger.Error("error while initializing wireguard component", "err", err)
			os.Exit(CodeInitWireguard)
		}
	}

	if slices.Contains(cfg.Components, "router") {
		router := router.NewRouter(net, cfg.Router, logger.With("sub", "router"))
		if err := controllerruntime.Register(router); err != nil {
			logger.Error("error while initializing router component", "err", err)
			os.Exit(CodeInitRouter)
		}
	}

	if slices.Contains(cfg.Components, "cni") {
		cni, err := cni.NewCNI(net, fs, cfg.CNI, logger.With("sub", "cni"))
		if err != nil {
			logger.Error("error while initializing cni component", "err", err)
			os.Exit(CodeInitCNI)
		}

		if err := controllerruntime.Register(cni); err != nil {
			logger.Error("error while initializing cni component", "err", err)
			os.Exit(CodeInitCNI)
		}
	}

	run.Add("observability", observability, nil)
	run.Add("controllerruntime", controllerruntime, nil)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run.Run(ctx); err != nil {
		logger.Error("error while running net components", "err", err)
		os.Exit(CodeRun)
	}
}
