package store

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// StoreSpec is the on-disk form of StoreConfig.
type StoreSpec struct {
	Timeout config.Value[time.Duration] `toml:"timeout"`
	Type    config.Value[string]        `toml:"type"`
	URL     config.Value[string]        `toml:"url"`
}

// Resolve returns the runtime bottin store configuration.
func (c StoreSpec) Resolve() StoreConfig {
	return StoreConfig{
		Timeout: c.Timeout.Or(time.Minute),
		Type:    c.Type.Or("mem"),
		URL:     c.URL.Or(""),
	}
}

// Ensure StoreSpec implements config.Resolver[StoreConfig].
var _ config.Resolver[StoreConfig] = StoreSpec{}
