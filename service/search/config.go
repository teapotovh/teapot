package search

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/embed"
	"github.com/teapotovh/teapot/service/search/store"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Store store.StoreSpec `toml:"store"`
	Embed embed.Spec      `toml:"embed"`
}

// Resolve returns the runtime search configuration.
func (c Spec) Resolve() Config {
	return Config{
		Store: c.Store.Resolve(),
		Embed: c.Embed.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
