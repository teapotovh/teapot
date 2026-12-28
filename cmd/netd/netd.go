package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/kubelog"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/service/net"
	"github.com/teapotovh/teapot/service/net/cni"
	"github.com/teapotovh/teapot/service/net/local"
	"github.com/teapotovh/teapot/service/net/router"
	"github.com/teapotovh/teapot/service/net/wireguard"
)

const (
	CodeConfig              = -1
	CodeLog                 = -2
	CodeInitNet             = -3
	CodeInitWireguard       = -4
	CodeInitRouter          = -5
	CodeInitCNI             = -6
	CodeInitLoadBalancer    = -7
	CodeInitLoadBalancerARP = -8
	CodeRun                 = -9
)

type Config struct {
	Components []string
	Log        log.LogConfig
	Net        net.NetConfig
	Local      local.LocalConfig
	Wireguard  wireguard.WireguardConfig
	Router     router.RouterConfig
	CNI        cni.CNIConfig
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

	net, err := net.NewNet(cfg.Net, logger.With("sub", "net"))
	if err != nil {
		logger.Error("error while initializing net controller", "err", err)
		os.Exit(CodeInitNet)
	}

	mgr := net.Manager()

	local, err := local.NewLocal(net, cfg.Local, logger.With("sub", "local"))
	if err != nil {
		logger.Error("error while initializing local component", "err", err)
		os.Exit(CodeInitNet)
	}

	if slices.Contains(cfg.Components, "local") {
		if err := local.Register(mgr); err != nil {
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
		if err := wireguard.Register(mgr); err != nil {
			logger.Error("error while initializing wireguard component", "err", err)
			os.Exit(CodeInitWireguard)
		}
	}

	if slices.Contains(cfg.Components, "router") {
		router := router.NewRouter(net, cfg.Router, logger.With("sub", "router"))
		if err := router.Register(mgr); err != nil {
			logger.Error("error while initializing router component", "err", err)
			os.Exit(CodeInitRouter)
		}
	}

	if slices.Contains(cfg.Components, "cni") {
		cni, err := cni.NewCNI(net, cfg.CNI, logger.With("sub", "cni"))
		if err != nil {
			logger.Error("error while initializing cni component", "err", err)
			os.Exit(CodeInitCNI)
		}

		if err := cni.Register(mgr); err != nil {
			logger.Error("error while initializing cni component", "err", err)
			os.Exit(CodeInitCNI)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := mgr.Start(ctx); err != nil {
		logger.Error("error while running net controllers", "err", err)
		os.Exit(CodeRun)
	}
}
