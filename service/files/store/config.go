package store

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/s3cache"
)

const defaultQuota = 8 << 30

// Spec is the on-disk form of Config.
type Spec struct {
	URL   config.Value[string] `toml:"url"`
	S3    s3cache.Spec         `toml:"cache"`
	Quota config.Value[int64]  `toml:"quota"`
}

// Resolve returns the runtime file store configuration.
func (c Spec) Resolve() Config {
	return Config{
		URL:   c.URL.Or(""),
		S3:    c.S3.Resolve(),
		Quota: c.Quota.Or(defaultQuota),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
