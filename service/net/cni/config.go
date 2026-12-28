package cni

import "github.com/teapotovh/teapot/lib/config"

// CNISpec is the on-disk form of CNIConfig.
type CNISpec struct {
	Device config.Value[string] `toml:"device"`
	Path   config.Value[string] `toml:"path"`
}

// Resolve returns the runtime CNI configuration.
func (c CNISpec) Resolve() CNIConfig {
	return CNIConfig{
		Device: c.Device.Or("cni0"),
		Path:   c.Path.Or("/etc/cni/net.d"),
	}
}

// Ensure CNISpec implements config.Resolver[CNIConfig].
var _ config.Resolver[CNIConfig] = CNISpec{}
