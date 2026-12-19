package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"syscall"

	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/kubelog"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/service/net"
	"github.com/teapotovh/teapot/service/net/cni"
	"github.com/teapotovh/teapot/service/net/local"
	"github.com/teapotovh/teapot/service/net/router"
	"github.com/teapotovh/teapot/service/net/wireguard"
)

const (
	CodeLog                 = -1
	CodeInitNet             = -2
	CodeInitWireguard       = -3
	CodeInitRouter          = -4
	CodeInitCNI             = -5
	CodeInitLoadBalancer    = -6
	CodeInitLoadBalancerARP = -7
	CodeRun                 = -8
)

var defaultComponents = []string{
	"local",
	"wireguard",
	"router",
	"cni",
}

func main() {
	components := flag.StringSliceP("components", "c", defaultComponents, "list of components to run")

	fs, getNetConfig := net.NetFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	fs, getLogConfig := log.LogFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	fs, getLocalConfig := local.LocalFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	fs, getWireguardConfig := wireguard.WireguardFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	fs, getRouterConfig := router.RouterFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	fs, getCNIConfig := cni.CNIFlagSet()
	flag.CommandLine.AddFlagSet(fs)
	flag.Parse()

	logger, err := log.NewLogger(getLogConfig())
	if err != nil {
		// This is the only place where we use the default slog logger,
		// as our internal one has not been setup yet.
		slog.Error("error while configuring the logger", "err", err) //nolint:sloglint
		os.Exit(CodeLog)
	}

	kubelog.WithLogger(logger.With("sub", "klog"))

	net, err := net.NewNet(getNetConfig(), logger.With("sub", "net"))
	if err != nil {
		logger.Error("error while initializing net controller", "err", err)
		os.Exit(CodeInitNet)
	}

	mgr := net.Manager()

	local, err := local.NewLocal(net, getLocalConfig(), logger.With("sub", "local"))
	if err != nil {
		logger.Error("error while initializing local component", "err", err)
		os.Exit(CodeInitNet)
	}

	if slices.Contains(*components, "local") {
		if err := local.Register(mgr); err != nil {
			logger.Error("error while initializing local component", "err", err)
			os.Exit(CodeInitNet)
		}
	}

	if slices.Contains(*components, "wireguard") {
		wireguard := wireguard.NewWireguard(
			net,
			getWireguardConfig(),
			local.PrivateKey(),
			logger.With("sub", "wireguard"),
		)
		if err := wireguard.Register(mgr); err != nil {
			logger.Error("error while initializing wireguard component", "err", err)
			os.Exit(CodeInitWireguard)
		}
	}

	if slices.Contains(*components, "router") {
		router := router.NewRouter(net, getRouterConfig(), logger.With("sub", "router"))
		if err := router.Register(mgr); err != nil {
			logger.Error("error while initializing router component", "err", err)
			os.Exit(CodeInitRouter)
		}
	}

	if slices.Contains(*components, "cni") {
		cni, err := cni.NewCNI(net, getCNIConfig(), logger.With("sub", "cni"))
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
