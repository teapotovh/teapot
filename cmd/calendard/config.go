package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httpsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/calendar"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Log           log.LogSpec                     `toml:"log"`
	Observability observability.ObservabilitySpec `toml:"observability"`
	HTTPSrv       httpsrv.HTTPSrvSpec             `toml:"httpsrv"`
	Calendar      calendar.CalendarSpec           `toml:"calendar"`
}

// Resolve returns the runtime calendard configuration.
func (c Spec) Resolve() Config {
	c.Observability.Tracing.ServiceName = c.Observability.Tracing.ServiceName.WithDefault("calendar")

	return Config{
		Log:           c.Log.Resolve(),
		Observability: c.Observability.Resolve(),
		HTTPSrv:       c.HTTPSrv.Resolve(),
		Calendar:      c.Calendar.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
