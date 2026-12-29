package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/files/garbagecollector"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Log              log.LogSpec                     `toml:"log"`
	Observability    observability.ObservabilitySpec `toml:"observability"`
	GarbageCollector garbagecollector.Spec           `toml:"garbagecollector"`
}

// Resolve returns the runtime garbage collector configuration.
func (c Spec) Resolve() Config {
	c.Observability.Tracing.ServiceName = c.Observability.Tracing.ServiceName.WithDefault("files-garbagecollector")

	return Config{
		Log:              c.Log.Resolve(),
		Observability:    c.Observability.Resolve(),
		GarbageCollector: c.GarbageCollector.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
