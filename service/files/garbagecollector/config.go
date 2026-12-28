package garbagecollector

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/s3"
)

// Spec is the on-disk form of Config.
type Spec struct {
	URL         config.Value[string]        `toml:"url"`
	S3          s3.Spec                     `toml:"s3"`
	GracePeriod config.Value[time.Duration] `toml:"grace_period"`
}

// Resolve returns the runtime garbage collector configuration.
func (c Spec) Resolve() Config {
	return Config{
		URL:         c.URL.Or(""),
		S3:          c.S3.Resolve(),
		GracePeriod: c.GracePeriod.Or(DefaultGracePeriod),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
