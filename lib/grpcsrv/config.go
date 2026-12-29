package grpcsrv

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// GRPCSrvSpec is the on-disk form of GRPCSrvConfig.
type GRPCSrvSpec struct {
	Address       config.Value[string]        `toml:"address"`
	ShutdownDelay config.Value[time.Duration] `toml:"shutdown_delay"`
}

// Resolve returns the runtime gRPC server configuration.
func (c GRPCSrvSpec) Resolve() GRPCSrvConfig {
	return GRPCSrvConfig{
		Address:       c.Address.Or("0.0.0.0:8147"),
		ShutdownDelay: c.ShutdownDelay.Or(time.Second),
	}
}

// Ensure GRPCSrvSpec implements config.Resolver[GRPCSrvConfig].
var _ config.Resolver[GRPCSrvConfig] = GRPCSrvSpec{}
