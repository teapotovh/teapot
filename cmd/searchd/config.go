package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/grpcsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/search"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Log           log.LogSpec                     `toml:"log"`
	Observability observability.ObservabilitySpec `toml:"observability"`
	GRPCSrv       grpcsrv.GRPCSrvSpec             `toml:"grpcsrv"`
	Search        search.Spec                     `toml:"search"`
}

// Resolve returns the runtime searched configuration.
func (c Spec) Resolve() Config {
	c.Observability.Tracing.ServiceName = c.Observability.Tracing.ServiceName.WithDefault("search")

	return Config{
		Log:           c.Log.Resolve(),
		Observability: c.Observability.Resolve(),
		GRPCSrv:       c.GRPCSrv.Resolve(),
		Search:        c.Search.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
