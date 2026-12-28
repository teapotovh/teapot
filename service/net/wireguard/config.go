package wireguard

import "github.com/teapotovh/teapot/lib/config"

// WireguardSpec is the on-disk form of WireguardConfig.
type WireguardSpec struct {
	Device config.Value[string] `toml:"device"`
}

// Resolve returns the runtime wireguard configuration.
func (c WireguardSpec) Resolve() WireguardConfig {
	return WireguardConfig{Device: c.Device.Or(DefaultWireguardDevice)}
}

// Ensure WireguardSpec implements config.Resolver[WireguardConfig].
var _ config.Resolver[WireguardConfig] = WireguardSpec{}
