package local

import "github.com/teapotovh/teapot/lib/config"

// LocalSpec is the on-disk form of LocalConfig.
type LocalSpec struct {
	Path config.Value[string] `toml:"path"`
}

// Resolve returns the runtime local configuration.
func (c LocalSpec) Resolve() LocalConfig {
	return LocalConfig{Path: c.Path.Or("/var/lib/teapot/net/local")}
}

// Ensure LocalSpec implements config.Resolver[LocalConfig].
var _ config.Resolver[LocalConfig] = LocalSpec{}
