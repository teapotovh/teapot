package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httpsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/alert"
	"github.com/teapotovh/teapot/service/alert/alertmanager"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Components    config.Value[[]string]          `toml:"components"`
	Log           log.LogSpec                     `toml:"log"`
	Observability observability.ObservabilitySpec `toml:"observability"`
	HTTPSrv       httpsrv.HTTPSrvSpec             `toml:"httpsrv"`
	Alert         alert.AlertSpec                 `toml:"alert"`
	AlertManager  alertmanager.AlertManagerSpec   `toml:"alertmanager"`
}

// Resolve returns the runtime alertd configuration.
func (c Spec) Resolve() Config {
	c.Observability.Tracing.ServiceName = c.Observability.Tracing.ServiceName.WithDefault("alert")

	return Config{
		Components:    c.Components.Or([]string{"alertmanager"}),
		Log:           c.Log.Resolve(),
		Observability: c.Observability.Resolve(),
		HTTPSrv:       c.HTTPSrv.Resolve(),
		Alert:         c.Alert.Resolve(),
		AlertManager:  c.AlertManager.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
