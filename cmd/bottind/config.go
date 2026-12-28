package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/ldapsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/bottin"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Log           log.LogSpec                     `toml:"log"`
	Observability observability.ObservabilitySpec `toml:"observability"`
	LDAPSrv       ldapsrv.LDAPSrvSpec             `toml:"ldapsrv"`
	Bottin        bottin.BottinSpec               `toml:"bottin"`
}

// Resolve returns the runtime bottind configuration.
func (c Spec) Resolve() Config {
	c.Observability.Tracing.ServiceName = c.Observability.Tracing.ServiceName.WithDefault("bottin")

	return Config{
		Log:           c.Log.Resolve(),
		Observability: c.Observability.Resolve(),
		LDAPSrv:       c.LDAPSrv.Resolve(),
		Bottin:        c.Bottin.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
