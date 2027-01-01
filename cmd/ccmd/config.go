package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/ccm"
	"github.com/teapotovh/teapot/service/ccm/externalip"
	"github.com/teapotovh/teapot/service/ccm/internalip"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Components        config.Value[[]string]          `toml:"components"`
	Log               log.LogSpec                     `toml:"log"`
	Observability     observability.ObservabilitySpec `toml:"observability"`
	ControllerRuntime controllerruntime.ManagerSpec   `toml:"controller_runtime"`
	CCM               ccm.CCMSpec                     `toml:"ccm"`
	ExternalIP        externalip.ExternalIPSpec       `toml:"externalip"`
	InternalIP        internalip.InternalIPSpec       `toml:"internalip"`
}

// Resolve returns the runtime ccmd configuration.
func (c Spec) Resolve() Config {
	return Config{
		Components:        c.Components.Or([]string{"externalip", "internalip", "initialize"}),
		Log:               c.Log.Resolve(),
		Observability:     c.Observability.Resolve(),
		ControllerRuntime: c.ControllerRuntime.Resolve(),
		CCM:               c.CCM.Resolve(),
		ExternalIP:        c.ExternalIP.Resolve(),
		InternalIP:        c.InternalIP.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
