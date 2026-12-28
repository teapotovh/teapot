package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/service/files/indexer"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Log           log.LogSpec                     `toml:"log"`
	Observability observability.ObservabilitySpec `toml:"observability"`
	Indexer       indexer.Spec                    `toml:"indexer"`
}

// Resolve returns the runtime files indexer configuration.
func (c Spec) Resolve() Config {
	c.Observability.Tracing.ServiceName = c.Observability.Tracing.ServiceName.WithDefault("files-indexer")

	return Config{
		Log:           c.Log.Resolve(),
		Observability: c.Observability.Resolve(),
		Indexer:       c.Indexer.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
