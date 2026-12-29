package router

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/service/net/wireguard"
)

// RouterSpec is the on-disk form of RouterConfig.
type RouterSpec struct {
	Device config.Value[string] `toml:"device"`
}

// Resolve returns the runtime router configuration.
func (c RouterSpec) Resolve() RouterConfig {
	return RouterConfig{Device: c.Device.Or(wireguard.DefaultWireguardDevice)}
}

// Ensure RouterSpec implements config.Resolver[RouterConfig].
var _ config.Resolver[RouterConfig] = RouterSpec{}
