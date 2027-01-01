package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
)

const defaultLeaderElectionID = "teapot-loadbalancer"

// Spec is the on-disk form of Config.
type Spec struct {
	Log               log.LogSpec                     `toml:"log"`
	Observability     observability.ObservabilitySpec `toml:"observability"`
	ControllerRuntime controllerruntime.ManagerSpec   `toml:"controller_runtime"`
}

// Resolve returns the runtime loadbalancerd configuration.
func (c Spec) Resolve() Config {
	runtime := c.ControllerRuntime.Resolve()
	runtime.LeaderElection = true

	if runtime.LeaderElectionID == "" {
		runtime.LeaderElectionID = defaultLeaderElectionID
	}

	return Config{
		Log:               c.Log.Resolve(),
		Observability:     c.Observability.Resolve(),
		ControllerRuntime: runtime,
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
