package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/net"
	"github.com/teapotovh/teapot/service/net/cni"
	"github.com/teapotovh/teapot/service/net/local"
	"github.com/teapotovh/teapot/service/net/router"
	"github.com/teapotovh/teapot/service/net/wireguard"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Components        config.Value[[]string]          `toml:"components"`
	Log               log.LogSpec                     `toml:"log"`
	Observability     observability.ObservabilitySpec `toml:"observability"`
	ControllerRuntime controllerruntime.ManagerSpec   `toml:"controller_runtime"`
	Net               net.NetSpec                     `toml:"net"`
	Local             local.LocalSpec                 `toml:"local"`
	Wireguard         wireguard.WireguardSpec         `toml:"wireguard"`
	Router            router.RouterSpec               `toml:"router"`
	CNI               cni.CNISpec                     `toml:"cni"`
}

// Resolve returns the runtime netd configuration.
func (c Spec) Resolve() Config {
	return Config{
		Components:        c.Components.Or([]string{"local", "wireguard", "router", "cni"}),
		Log:               c.Log.Resolve(),
		Observability:     c.Observability.Resolve(),
		ControllerRuntime: c.ControllerRuntime.Resolve(),
		Net:               c.Net.Resolve(),
		Local:             c.Local.Resolve(),
		Wireguard:         c.Wireguard.Resolve(),
		Router:            c.Router.Resolve(),
		CNI:               c.CNI.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
