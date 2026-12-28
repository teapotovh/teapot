package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/grpcsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/embed"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Log           log.LogSpec                     `toml:"log"`
	Observability observability.ObservabilitySpec `toml:"observability"`
	GRPCSrv       grpcsrv.GRPCSrvSpec             `toml:"grpcsrv"`
	Embed         embed.EmbedSpec                 `toml:"embed"`
}

// Resolve returns the runtime embedd configuration.
func (c Spec) Resolve() Config {
	c.Observability.Tracing.ServiceName = c.Observability.Tracing.ServiceName.WithDefault("embed")

	return Config{
		Log:           c.Log.Resolve(),
		Observability: c.Observability.Resolve(),
		GRPCSrv:       c.GRPCSrv.Resolve(),
		Embed:         c.Embed.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
