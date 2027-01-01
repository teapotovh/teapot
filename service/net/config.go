package net

import (
	"github.com/teapotovh/teapot/lib/config"
)

// NetConfig is the configuration for the net service.
type NetConfig struct {
	Node string
}

// NetSpec is the on-disk form of NetConfig.
type NetSpec struct {
	Node config.Value[string] `toml:"node"`
}

// Resolve returns the runtime net configuration.
func (c NetSpec) Resolve() NetConfig {
	return NetConfig{
		Node: c.Node.Or(""),
	}
}

// Ensure NetSpec implements config.Resolver[NetConfig].
var _ config.Resolver[NetConfig] = NetSpec{}
