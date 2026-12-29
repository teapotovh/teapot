package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httpsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/staticsite"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Log           log.LogSpec                     `toml:"log"`
	Observability observability.ObservabilitySpec `toml:"observability"`
	HTTPSrv       httpsrv.HTTPSrvSpec             `toml:"httpsrv"`
	StaticSite    staticsite.Spec                 `toml:"staticsite"`
}

// Resolve returns the runtime staticsited configuration.
func (c Spec) Resolve() Config {
	c.Observability.Tracing.ServiceName = c.Observability.Tracing.ServiceName.WithDefault("staticsite")

	return Config{
		Log:           c.Log.Resolve(),
		Observability: c.Observability.Resolve(),
		HTTPSrv:       c.HTTPSrv.Resolve(),
		StaticSite:    c.StaticSite.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
