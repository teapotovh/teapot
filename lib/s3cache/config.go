package s3cache

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/s3"
)

// Spec is the on-disk form of Config.
type Spec struct {
	S3   s3.Spec              `toml:"s3"`
	Path config.Value[string] `toml:"path"`
}

// Resolve returns the runtime S3 cache configuration.
func (c Spec) Resolve() Config {
	return Config{
		S3:   c.S3.Resolve(),
		Path: c.Path.Or("/s3cache"),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
