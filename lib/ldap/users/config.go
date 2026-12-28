package users

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// CacheSpec is the on-disk form of CacheConfig.
type CacheSpec struct {
	Interval config.Value[time.Duration] `toml:"interval"`
}

// Resolve returns the runtime user cache configuration.
func (c CacheSpec) Resolve() CacheConfig {
	return CacheConfig{Interval: c.Interval.Or(5 * time.Minute)}
}

// Ensure CacheSpec implements config.Resolver[CacheConfig].
var _ config.Resolver[CacheConfig] = CacheSpec{}
