package internalip

import (
	"net/netip"

	"github.com/teapotovh/teapot/lib/config"
)

// InternalIPSpec is the on-disk form of InternalIPConfig.
type InternalIPSpec struct {
	Network config.Value[netip.Prefix] `toml:"network"`
}

// Resolve returns the runtime internal IP configuration.
func (c InternalIPSpec) Resolve() InternalIPConfig {
	return InternalIPConfig{Network: c.Network.Or(ipNetToPrefix(InternalPrefix))}
}

// Ensure InternalIPSpec implements config.Resolver[InternalIPConfig].
var _ config.Resolver[InternalIPConfig] = InternalIPSpec{}
