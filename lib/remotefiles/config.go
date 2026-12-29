package remotefiles

import "github.com/teapotovh/teapot/lib/config"

// Spec is the on-disk form of Config.
type Spec struct {
	Address config.Value[string] `toml:"address"`
}

// Resolve returns the runtime remote files configuration.
func (c Spec) Resolve() Config {
	return Config{Address: c.Address.Or("127.0.0.1:8147")}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
